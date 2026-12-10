// Package term relays the host terminal through a pseudo-terminal, so that no
// host terminal file descriptor enters the sandbox.
//
// If any of stdin, stdout or stderr is a terminal, Start opens a new
// pseudo-terminal and hands out its slave side in place of every terminal
// descriptor. Non-terminal descriptors pass through unchanged.
//
// Signal handling belongs to the caller (hostrun). It must call Restore on
// every exit path: with defer (also on panic) and from its handler for fatal
// signals. Restore is idempotent and safe to call from any goroutine.
package term

import (
	"errors"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	xterm "golang.org/x/term"
)

// settleTime is how long Stop waits for late terminal replies before it
// discards pending host input.
const settleTime = 100 * time.Millisecond

// Relay copies bytes between the host terminal and a pseudo-terminal.
type Relay struct {
	stdin, stdout, stderr *os.File // what to give to the sandbox

	active bool
	master *os.File
	slave  *os.File
	host   *os.File // terminal used for window size and flush
	out    *os.File // terminal that receives the output
	in     *os.File // host stdin when it is a terminal, else nil

	state     *xterm.State
	restoreMu sync.Once

	stopPipeR, stopPipeW int
	winch                chan os.Signal
	winchDone            chan struct{}
	inDone, outDone      chan struct{}
	stopOnce             sync.Once
}

// Start sets up the relay for the given host descriptors. It never reads
// os.Stdin and friends itself. If none of them is a terminal, the returned
// relay does nothing and hands the originals back.
func Start(stdin, stdout, stderr *os.File) (*Relay, error) {
	r := &Relay{stdin: stdin, stdout: stdout, stderr: stderr}
	inTTY, outTTY, errTTY := isTerminal(stdin), isTerminal(stdout), isTerminal(stderr)
	if !inTTY && !outTTY && !errTTY {
		return r, nil
	}
	switch {
	case inTTY:
		r.host = stdin
	case outTTY:
		r.host = stdout
	default:
		r.host = stderr
	}
	switch {
	case outTTY:
		r.out = stdout
	case errTTY:
		r.out = stderr
	default:
		r.out = stdin
	}

	master, slave, err := OpenPTY()
	if err != nil {
		return nil, err
	}
	r.master, r.slave = master, slave
	if err := copyWinsize(r.host, master); err != nil {
		r.closePTY()
		return nil, err
	}
	if inTTY {
		r.in = stdin
		var p [2]int
		if err := unix.Pipe2(p[:], unix.O_CLOEXEC); err != nil {
			r.closePTY()
			return nil, err
		}
		r.stopPipeR, r.stopPipeW = p[0], p[1]
		st, err := xterm.MakeRaw(int(stdin.Fd()))
		if err != nil {
			r.closePipe()
			r.closePTY()
			return nil, err
		}
		r.state = st
	}
	r.active = true
	if inTTY {
		r.stdin = slave
	}
	if outTTY {
		r.stdout = slave
	}
	if errTTY {
		r.stderr = slave
	}

	r.winch = make(chan os.Signal, 1)
	r.winchDone = make(chan struct{})
	signal.Notify(r.winch, syscall.SIGWINCH)
	go r.winchLoop()

	r.outDone = make(chan struct{})
	go r.copyOut()
	if inTTY {
		r.inDone = make(chan struct{})
		go r.copyIn()
	}
	return r, nil
}

// Stdin returns the descriptor to use as the sandbox's standard input.
func (r *Relay) Stdin() *os.File { return r.stdin }

// Stdout returns the descriptor to use as the sandbox's standard output.
func (r *Relay) Stdout() *os.File { return r.stdout }

// Stderr returns the descriptor to use as the sandbox's standard error.
func (r *Relay) Stderr() *os.File { return r.stderr }

func (r *Relay) winchLoop() {
	defer close(r.winchDone)
	for range r.winch {
		_ = copyWinsize(r.host, r.master)
	}
}

func copyWinsize(from, to *os.File) error {
	ws, err := unix.IoctlGetWinsize(int(from.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return err
	}
	return unix.IoctlSetWinsize(int(to.Fd()), unix.TIOCSWINSZ, ws)
}

// copyOut copies pseudo-terminal output to the host terminal until the
// master is closed, reports an error (EIO once every slave is closed) or its
// read deadline passes.
func (r *Relay) copyOut() {
	defer close(r.outDone)
	buf := make([]byte, 32*1024)
	for {
		n, err := r.master.Read(buf)
		if n > 0 {
			if _, werr := r.out.Write(buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// copyIn copies host input to the master until the stop pipe is closed. It
// polls instead of blocking in read, so it can stop without closing the
// host's stdin.
func (r *Relay) copyIn() {
	defer close(r.inDone)
	fd := int(r.in.Fd())
	buf := make([]byte, 4096)
	for {
		fds := []unix.PollFd{
			{Fd: int32(fd), Events: unix.POLLIN},
			{Fd: int32(r.stopPipeR), Events: unix.POLLIN},
		}
		if _, err := unix.Poll(fds, -1); err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			return
		}
		if fds[1].Revents != 0 {
			return
		}
		if fds[0].Revents&(unix.POLLIN) == 0 {
			if fds[0].Revents != 0 { // hangup or error
				return
			}
			continue
		}
		n, err := unix.Read(fd, buf)
		if err != nil {
			if errors.Is(err, unix.EINTR) || errors.Is(err, unix.EAGAIN) {
				continue
			}
			return
		}
		if n == 0 {
			return
		}
		if _, err := r.master.Write(buf[:n]); err != nil {
			return
		}
	}
}

// Stop ends the relay: it stops copying, waits about 100 ms, discards pending
// host input and restores the terminal. It is safe to call more than once.
// Call it after the sandboxed program has exited.
func (r *Relay) Stop() {
	r.stopOnce.Do(r.stop)
}

func (r *Relay) stop() {
	if !r.active {
		return
	}
	start := time.Now()
	// Stop host input first, without closing the host's stdin.
	if r.inDone != nil {
		_ = unix.Close(r.stopPipeW)
		r.stopPipeW = -1
		// Stopping never waits on a blocked write: if the program stopped
		// reading, the input copier may be blocked writing to the master.
		// The master is non-blocking and in Go's poller, so a deadline in
		// the past wakes a pending Write at once. Undelivered input is
		// dropped, as the flush below would drop it anyway. Waits that
		// follow are bounded: inDone by this deadline (the copier's poll
		// wakes on the stop pipe), outDone by the read deadline below.
		_ = r.master.SetWriteDeadline(time.Now())
		<-r.inDone
	}
	// Output already written by the program is still copied: closing our
	// slave makes the master report EIO once the buffer is drained. The
	// deadline bounds the wait if some other process keeps the slave open.
	_ = r.slave.Close()
	_ = r.master.SetReadDeadline(start.Add(settleTime))
	<-r.outDone
	if d := settleTime - time.Since(start); d > 0 {
		time.Sleep(d)
	}
	_ = unix.IoctlSetInt(int(r.host.Fd()), unix.TCFLSH, unix.TCIFLUSH)
	signal.Stop(r.winch)
	close(r.winch)
	<-r.winchDone // bounded: the loop only runs one ioctl per signal, then sees the closed channel
	_ = r.master.Close()
	r.closePipe()
	r.Restore()
}

// Restore puts the host terminal back into the state it had before Start.
// It is idempotent and safe to call from any goroutine, including a signal
// handler and a deferred recover.
func (r *Relay) Restore() {
	r.restoreMu.Do(func() {
		if r.state != nil {
			_ = xterm.Restore(int(r.in.Fd()), r.state)
		}
	})
}

func (r *Relay) closePTY() {
	_ = r.master.Close()
	_ = r.slave.Close()
}

func (r *Relay) closePipe() {
	_ = unix.Close(r.stopPipeR)
	if r.stopPipeW >= 0 {
		_ = unix.Close(r.stopPipeW)
	}
}
