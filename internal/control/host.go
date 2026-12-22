package control

import (
	"net"
	"os"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/unix"
)

// Listener is the host side of the channel. It treats all input that it reads
// as untrusted. It implements net.Listener over the connections that the
// sandbox sends.
type Listener struct {
	conn    *net.UnixConn
	queue   chan net.Conn
	started chan struct{}
	done    chan struct{} // closed when the read loop ends
	stopped chan struct{} // holds one token while a report is waiting

	stops atomic.Int64

	open      atomic.Int32
	refused   atomic.Int64
	closeOnce sync.Once
}

// NewListener takes the host end of a Pair and starts to read from it. It takes
// ownership of f and closes it.
func NewListener(f *os.File) (*Listener, error) {
	uc, err := unixConn(f)
	if err != nil {
		return nil, err
	}
	l := &Listener{
		conn:    uc,
		queue:   make(chan net.Conn, MaxConns),
		started: make(chan struct{}),
		done:    make(chan struct{}),
		stopped: make(chan struct{}, 1),
	}
	go l.readLoop()
	return l, nil
}

// Started is closed when the `started` message arrives.
func (l *Listener) Started() <-chan struct{} { return l.started }

// Stopped receives a value after the program stopped. Reports that arrive
// before the receiver reads merge into one value, so Stops tells how many
// there were.
func (l *Listener) Stopped() <-chan struct{} { return l.stopped }

// Stops returns the number of stop reports that the sandbox sent.
func (l *Listener) Stops() int { return int(l.stops.Load()) }

// Done is closed when the channel closes, for any reason.
func (l *Listener) Done() <-chan struct{} { return l.done }

// Refused returns the number of refused connections that it received: invalid
// descriptors and connections over the cap.
func (l *Listener) Refused() int { return int(l.refused.Load()) }

// SendSignal asks the sandbox to send sig to the process group of the program.
func (l *Listener) SendSignal(sig unix.Signal) error {
	_, err := l.conn.Write(encodeSignal(sig))
	return err
}

// SendInbound gives the sandbox one inbound connection for in.Port. It sends a
// duplicate of in.Conn, so the caller keeps ownership and closes in.Conn.
// Several goroutines can call it at the same time: each message is one sendmsg.
func (l *Listener) SendInbound(in Inbound) error {
	_, _, err := l.conn.WriteMsgUnix(encodeInbound(in.Port), unix.UnixRights(int(in.Conn.Fd())), nil)
	return err
}

// Accept returns the next proxy connection that the sandbox sent.
func (l *Listener) Accept() (net.Conn, error) {
	select {
	case c := <-l.queue:
		return c, nil
	case <-l.done:
		select {
		case c := <-l.queue:
			return c, nil
		default:
		}
		return nil, net.ErrClosed
	}
}

// Close closes the channel and each connection that was not accepted.
func (l *Listener) Close() error {
	var err error
	l.closeOnce.Do(func() { err = l.conn.Close() })
	<-l.done
	for {
		select {
		case c := <-l.queue:
			c.Close()
		default:
			return err
		}
	}
}

type addr struct{}

func (addr) Network() string { return "unix" }
func (addr) String() string  { return "masen-control" }

// Addr returns a placeholder address.
func (l *Listener) Addr() net.Addr { return addr{} }

// slotConn gives its slot back once, when it is closed.
type slotConn struct {
	*net.UnixConn
	once sync.Once
	l    *Listener
}

func (c *slotConn) Close() error {
	err := c.UnixConn.Close()
	c.once.Do(func() { c.l.open.Add(-1) })
	return err
}

func (l *Listener) readLoop() {
	defer close(l.done)
	defer l.conn.Close()
	gotStart := false
	buf := make([]byte, readBuf)
	oob := make([]byte, unix.CmsgSpace(4))
	for {
		n, oobn, flags, _, err := l.conn.ReadMsgUnix(buf, oob)
		if err != nil {
			return
		}
		fds := parseFDs(oob[:oobn])
		if flags&(unix.MSG_CTRUNC|unix.MSG_TRUNC) != 0 {
			closeFDs(fds)
			return
		}
		kind, err := classifyHost(buf[:n], len(fds))
		if err != nil {
			closeFDs(fds)
			return
		}
		switch kind {
		case hostStarted:
			if gotStart {
				return
			}
			gotStart = true
			close(l.started)
		case hostStopped:
			l.stops.Add(1)
			select {
			case l.stopped <- struct{}{}:
			default:
			}
		case hostConn:
			l.takeConn(fds[0])
		}
	}
}

// parseFDs returns all descriptors in the control data. If the control data is
// malformed, it returns the descriptors that it could parse. The caller closes
// them.
func parseFDs(oob []byte) []int {
	var fds []int
	msgs, _ := unix.ParseSocketControlMessage(oob)
	for i := range msgs {
		if r, err := unix.ParseUnixRights(&msgs[i]); err == nil {
			fds = append(fds, r...)
		}
	}
	return fds
}

func closeFDs(fds []int) {
	for _, fd := range fds {
		unix.Close(fd)
	}
}

// validSocket checks that fd is a stream socket in the AF_UNIX domain.
func validSocket(fd int) bool {
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFSOCK {
		return false
	}
	if d, err := unix.GetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_DOMAIN); err != nil || d != unix.AF_UNIX {
		return false
	}
	if t, err := unix.GetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_TYPE); err != nil || t != unix.SOCK_STREAM {
		return false
	}
	return true
}

func (l *Listener) takeConn(fd int) {
	if !validSocket(fd) {
		l.refused.Add(1)
		unix.Close(fd)
		return
	}
	f := os.NewFile(uintptr(fd), "control-conn")
	uc, err := unixConn(f)
	if err != nil {
		l.refused.Add(1)
		return
	}
	if l.open.Add(1) > MaxConns {
		l.open.Add(-1)
		// Count before the close: the peer sees EOF on close and can read
		// Refused() immediately after.
		l.refused.Add(1)
		uc.Close()
		return
	}
	// The queue holds a maximum of MaxConns entries, and all are counted as
	// open. It has room for that number, so this never blocks.
	l.queue <- &slotConn{UnixConn: uc, l: l}
}
