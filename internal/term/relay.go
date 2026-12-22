// Package term relays the host terminal through a pseudo-terminal, so that no
// file descriptor of the host terminal enters the sandbox.
//
// If stdin, stdout or stderr is a terminal, Start opens a new pseudo-terminal
// and gives its slave side in place of each terminal descriptor. Descriptors
// that are not terminals pass through unchanged.
//
// The caller handles signals. It must defer Stop after Start succeeds. Stop
// restores the terminal.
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
// discards the pending host input. Without terminal input, it is only the
// maximum wait for the output to drain.
const settleTime = 100 * time.Millisecond

// Relay copies bytes between the host terminal and a pseudo-terminal.
type Relay struct {
	stdin, stdout, stderr *os.File // what to give to the sandbox

	master *os.File
	slave  *os.File
	host   *os.File // terminal for window size
	out    *os.File // terminal that receives the output
	in     *os.File // host stdin if it is a terminal, otherwise nil

	mu          sync.Mutex   // guards state and raw
	state       *xterm.State // the terminal state to restore; nil before raw mode
	raw         bool         // the host terminal is in raw mode and the input copier runs
	restoreOnce sync.Once

	wake            *wakePipe // stops the input copier; nil if there is no terminal input
	winch           chan os.Signal
	winchDone       chan struct{}
	inDone, outDone chan struct{}
	stopOnce        sync.Once
}

// Start sets up the relay for the given host descriptors. It never reads
// os.Stdin and the other standard files itself. If none of them is a terminal,
// the returned relay does nothing and returns the originals.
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
	if !inTTY {
		// The host terminal converts the newline. Clear ONLCR on the new
		// slave only, so that the output has no extra carriage return.
		if err := clearOnlcr(slave); err != nil {
			r.closePTY()
			return nil, err
		}
	}
	if inTTY {
		r.in = stdin
		wake, err := newWakePipe()
		if err != nil {
			r.closePTY()
			return nil, err
		}
		r.wake = wake
		st, err := xterm.MakeRaw(int(stdin.Fd()))
		if err != nil {
			r.wake.Close()
			r.closePTY()
			return nil, err
		}
		r.state, r.raw = st, true
	}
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

// Stdin returns the descriptor to use as the standard input of the sandbox.
func (r *Relay) Stdin() *os.File { return r.stdin }

// Stdout returns the descriptor to use as the standard output of the sandbox.
func (r *Relay) Stdout() *os.File { return r.stdout }

// Stderr returns the descriptor to use as the standard error of the sandbox.
func (r *Relay) Stderr() *os.File { return r.stderr }

func (r *Relay) winchLoop() {
	defer close(r.winchDone)
	for range r.winch {
		_ = copyWinsize(r.host, r.master)
	}
}

func clearOnlcr(slave *os.File) error {
	tio, err := unix.IoctlGetTermios(int(slave.Fd()), unix.TCGETS)
	if err != nil {
		return err
	}
	tio.Oflag &^= unix.ONLCR
	return unix.IoctlSetTermios(int(slave.Fd()), unix.TCSETS, tio)
}

func copyWinsize(from, to *os.File) error {
	ws, err := unix.IoctlGetWinsize(int(from.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return err
	}
	return unix.IoctlSetWinsize(int(to.Fd()), unix.TIOCSWINSZ, ws)
}

// copyOut copies the output of the pseudo-terminal to the host terminal. It
// stops when the master is closed, when it reports an error (EIO when all
// slaves are closed) or when its read deadline passes.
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

// copyIn copies host input to the master until the wake pipe is woken. It polls
// and does not block in read, so it can stop without a close of the host stdin.
func (r *Relay) copyIn() {
	defer close(r.inDone)
	fd := int(r.in.Fd())
	buf := make([]byte, 4096)
	for {
		fds := []unix.PollFd{
			{Fd: int32(fd), Events: unix.POLLIN},
			{Fd: int32(r.wake.Fd()), Events: unix.POLLIN},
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

// Suspendable reports whether Suspend can act: the host terminal is in raw
// mode and the relay copies its input.
func (r *Relay) Suspendable() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.raw
}

// Foreground reports whether the process group of masen is the foreground
// group of the terminal on stdin.
func (r *Relay) Foreground() bool {
	if r.in == nil {
		return false
	}
	pgrp, err := unix.IoctlGetInt(int(r.in.Fd()), unix.TIOCGPGRP)
	return err == nil && pgrp == unix.Getpgrp()
}

// Suspend stops the copy of the input, discards the pending host input and puts
// the host terminal back in the state that it had before raw mode. The output
// keeps its copy. Call it only if Suspendable is true, from the foreground
// process group. After a Suspend, call Resume or Stop.
func (r *Relay) Suspend() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.raw {
		return
	}
	r.stopInput()
	_ = unix.IoctlSetInt(int(r.in.Fd()), unix.TCFLSH, unix.TCIFLUSH)
	_ = xterm.Restore(int(r.in.Fd()), r.state)
	r.raw = false
}

// Resume saves the state of the host terminal again, sets raw mode, copies the
// window size and starts the copy of the input. Call it after Suspend, from
// the foreground process group: from a background group the call stops the
// process.
func (r *Relay) Resume() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.raw || r.in == nil {
		return nil
	}
	st, err := xterm.MakeRaw(int(r.in.Fd()))
	if err != nil {
		return err
	}
	r.state, r.raw = st, true
	_ = copyWinsize(r.host, r.master)
	r.startInput()
	return nil
}

// stopInput ends the input copier and waits for it. A pending write to the
// master gets a deadline in the past: the program can have stopped reading, and
// the copier must not block. The input that it did not deliver is dropped.
func (r *Relay) stopInput() {
	r.wake.Wake()
	_ = r.master.SetWriteDeadline(time.Now())
	<-r.inDone
}

// startInput starts a new input copier, after stopInput.
func (r *Relay) startInput() {
	var b [1]byte
	_, _ = unix.Read(r.wake.Fd(), b[:]) // empty the wake pipe; it is non-blocking
	_ = r.master.SetWriteDeadline(time.Time{})
	r.inDone = make(chan struct{})
	go r.copyIn()
}

// Stop ends the relay and restores the terminal. It stops the copy and waits
// for the output to drain, for a maximum of 100 ms. With terminal input, it
// then waits until 100 ms have passed, discards the pending host input and
// restores the terminal. Without terminal input, it does not wait more and
// leaves the queued input, also late replies of the terminal, for the next
// reader. It is safe to call more than once. Call it after the sandboxed
// program exited.
func (r *Relay) Stop() {
	r.stopOnce.Do(r.stop)
}

func (r *Relay) stop() {
	if r.master == nil {
		return
	}
	start := time.Now()
	// Stop host input first, without a close of the host stdin.
	if r.inDone != nil {
		// Stop never waits for a blocked write. The waits that follow are
		// bounded: inDone by the write deadline (the poll of the copier wakes
		// on the wake pipe) and outDone by the read deadline below. The flush
		// below drops undelivered input too.
		r.stopInput()
	}
	// Output that the program already wrote is still copied: when we close our
	// slave, the master reports EIO after the buffer is empty. The deadline
	// limits the wait if another process keeps the slave open.
	_ = r.slave.Close()
	_ = r.master.SetReadDeadline(start.Add(settleTime))
	<-r.outDone
	// Flush only a terminal that the relay reads. A background process group
	// that calls TCFLSH on a terminal that it does not own gets SIGTTOU and
	// stops. Without terminal input the relay left the host input alone, so
	// it does not wait for late replies either.
	if r.Suspendable() {
		if d := settleTime - time.Since(start); d > 0 {
			time.Sleep(d)
		}
		_ = unix.IoctlSetInt(int(r.in.Fd()), unix.TCFLSH, unix.TCIFLUSH)
	}
	signal.Stop(r.winch)
	close(r.winch)
	<-r.winchDone // bounded: the loop runs one ioctl for each signal and then sees the closed channel
	_ = r.master.Close()
	r.wake.Close()
	r.Restore()
}

// Restore puts the host terminal back in the state that it had before Start. It
// is idempotent and safe to call from any goroutine, also from a signal handler
// and a deferred recover.
func (r *Relay) Restore() {
	r.restoreOnce.Do(func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.raw {
			r.raw = false
			_ = xterm.Restore(int(r.in.Fd()), r.state)
		}
	})
}

func (r *Relay) closePTY() {
	_ = r.master.Close()
	_ = r.slave.Close()
}
