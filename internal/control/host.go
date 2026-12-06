package control

import (
	"fmt"
	"net"
	"os"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/unix"
)

// Listener is the host side of the channel. It treats everything it reads as
// untrusted input and implements net.Listener over the connections the
// sandbox sends.
type Listener struct {
	conn    *net.UnixConn
	queue   chan net.Conn
	started chan struct{}
	done    chan struct{} // closed when the read loop has ended
	exited  chan struct{}

	open     atomic.Int32
	refused  atomic.Int64
	gotStart bool // only used by the read loop
	closeMu  sync.Once
}

// NewListener takes the host end of a Pair and starts reading from it. It
// takes ownership of f and closes it.
func NewListener(f *os.File) (*Listener, error) {
	c, err := net.FileConn(f)
	f.Close()
	if err != nil {
		return nil, fmt.Errorf("control: %w", err)
	}
	uc, ok := c.(*net.UnixConn)
	if !ok {
		c.Close()
		return nil, fmt.Errorf("control: not a unix socket")
	}
	l := &Listener{
		conn:    uc,
		queue:   make(chan net.Conn, MaxConns),
		started: make(chan struct{}),
		done:    make(chan struct{}),
		exited:  make(chan struct{}),
	}
	go l.readLoop()
	return l, nil
}

// Started is closed when the `started` message arrives.
func (l *Listener) Started() <-chan struct{} { return l.started }

// Done is closed when the channel has closed, for any reason.
func (l *Listener) Done() <-chan struct{} { return l.done }

// Refused returns how many received connections were refused: invalid
// descriptors and connections over the cap.
func (l *Listener) Refused() int { return int(l.refused.Load()) }

// SendSignal asks the sandbox to deliver sig to the program's process group.
func (l *Listener) SendSignal(sig unix.Signal) error {
	_, err := l.conn.Write(encodeSignal(sig))
	return err
}

// Accept returns the next connection the sandbox sent.
func (l *Listener) Accept() (net.Conn, error) {
	select {
	case c := <-l.queue:
		return c, nil
	default:
	}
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

// Close closes the channel and every connection not yet accepted.
func (l *Listener) Close() error {
	var err error
	l.closeMu.Do(func() { err = l.conn.Close() })
	<-l.exited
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

// slotConn gives its slot back when it is closed, once.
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
	defer close(l.exited)
	defer close(l.done)
	defer l.conn.Close()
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
			if l.gotStart {
				return
			}
			l.gotStart = true
			close(l.started)
		case hostConn:
			l.takeConn(fds[0])
		}
	}
}

// parseFDs returns every descriptor in the control data. Malformed control
// data yields whatever could be parsed; the caller closes them.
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
	c, err := net.FileConn(f)
	f.Close()
	uc, ok := c.(*net.UnixConn)
	if err != nil || !ok {
		if err == nil {
			c.Close()
		}
		l.refused.Add(1)
		return
	}
	if l.open.Add(1) > MaxConns {
		l.open.Add(-1)
		// Count before closing: the peer sees EOF on close and may read
		// Refused() right after.
		l.refused.Add(1)
		uc.Close()
		return
	}
	// The queue holds at most MaxConns entries, all counted as open, so this
	// never blocks.
	l.queue <- &slotConn{UnixConn: uc, l: l}
}
