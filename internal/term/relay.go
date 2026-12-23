// Package term relays the host terminal through a pseudo-terminal, so that no
// file descriptor of the host terminal enters the sandbox.
//
// If stdin, stdout or stderr is a terminal, Start opens a new pseudo-terminal
// for each different host terminal and gives its slave side in place of each
// terminal descriptor. Descriptors that are not terminals pass through
// unchanged.
//
// The caller handles signals. It must defer Stop after Start succeeds. Stop
// restores the terminal.
package term

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	xterm "golang.org/x/term"
)

// settleTime is how long Stop waits for late terminal replies before it
// discards the pending host input.
const settleTime = 100 * time.Millisecond

// drainTime is the maximum time that Stop waits for the remaining output of all
// terminals together, for reads and for writes. A slow or paused terminal
// loses the rest.
const drainTime = 1500 * time.Millisecond

// hostPTY is one pseudo-terminal and the host terminal that it serves.
type hostPTY struct {
	id         uint32   // device number of the host terminal
	size       *os.File // host terminal that gives the window size
	out        *os.File // host terminal that receives the output; nil drops the output
	outIsStdin bool     // out is the host stdin, until a stdout or stderr descriptor replaces it
	master     *os.File // never use master.Fd(): hangup can close the file at any time
	slave      *os.File
	writer     *os.File      // extra descriptor of the host terminal for the output; the output copier closes it
	done       chan struct{} // closed when the output copier ends
}

// hangup closes the master, so that the program loses the terminal like a
// program without masen: its reads and writes fail and it gets SIGHUP if the
// terminal is its controlling terminal. The kernel hangs up the slave side for
// all holders, also for the slave that masen keeps open until Stop.
//
// Any goroutine can call it, also more than once. The copiers, the window size
// copy and Stop use the master only through its methods, which fail with
// os.ErrClosed after the close and never act on a reused descriptor number.
func (p *hostPTY) hangup() {
	_ = p.master.Close()
}

// Relay copies bytes between the host terminals and their pseudo-terminals.
type Relay struct {
	stdin, stdout, stderr *os.File // what to give to the sandbox

	ptys  []*hostPTY // one for each different host terminal
	input *hostPTY   // the pseudo-terminal of the host stdin; nil if stdin is not a terminal
	in    *os.File   // host stdin if it is a terminal, otherwise nil

	mu    sync.Mutex   // guards state and raw
	state *xterm.State // the terminal state to restore; nil before raw mode
	raw   bool         // the host terminal is in raw mode and the input copier runs

	wake      *wakePipe // stops the input copier; nil if there is no terminal input
	winch     chan os.Signal
	winchDone chan struct{}
	inDone    chan struct{}
	stopOnce  sync.Once
}

// Start sets up the relay for the given host descriptors. It never reads
// os.Stdin and the other standard files itself. If none of them is a terminal,
// the returned relay does nothing and returns the originals.
//
// Each different host terminal gets its own pseudo-terminal. Descriptors that
// are the same terminal share one, so the order of their output stays. If Start
// fails, it closes what it opened and leaves the host terminal unchanged.
func Start(stdin, stdout, stderr *os.File) (*Relay, error) {
	r := &Relay{stdin: stdin, stdout: stdout, stderr: stderr}
	// The host stdin comes first: its pseudo-terminal is the only one that
	// keeps ONLCR, because the host terminal is in raw mode and converts nothing.
	hosts := []*os.File{stdin, stdout, stderr}
	targets := []**os.File{&r.stdin, &r.stdout, &r.stderr}
	for i, host := range hosts {
		if !isTerminal(host) {
			continue
		}
		p, err := r.ptyFor(host, i == 0)
		if err != nil {
			r.closePTYs()
			return nil, err
		}
		*targets[i] = p.slave
	}
	if len(r.ptys) == 0 {
		return r, nil
	}
	for _, p := range r.ptys {
		if p.outIsStdin {
			r.reopenForWrite(p)
		}
	}
	if isTerminal(stdin) {
		r.in = stdin
		r.input = r.ptys[0]
		wake, err := newWakePipe()
		if err != nil {
			r.closePTYs()
			return nil, err
		}
		r.wake = wake
		st, err := xterm.MakeRaw(int(stdin.Fd()))
		if err != nil {
			r.wake.Close()
			r.closePTYs()
			return nil, err
		}
		r.state, r.raw = st, true
	}

	r.winch = make(chan os.Signal, 1)
	r.winchDone = make(chan struct{})
	signal.Notify(r.winch, syscall.SIGWINCH)
	go r.winchLoop()

	for _, p := range r.ptys {
		go r.copyOut(p)
	}
	if r.in != nil {
		r.inDone = make(chan struct{})
		go r.copyIn()
	}
	return r, nil
}

// ptyFor returns the pseudo-terminal of the host terminal. It opens a new one
// if no earlier descriptor is the same terminal. A descriptor whose device
// number is not known is an error, because a wrong guess would split the
// output of one terminal or break its line ends.
func (r *Relay) ptyFor(host *os.File, isStdin bool) (*hostPTY, error) {
	id, err := unix.IoctlGetUint32(int(host.Fd()), unix.TIOCGDEV)
	if err != nil {
		return nil, fmt.Errorf("get terminal device number: %w", err)
	}
	for _, p := range r.ptys {
		if p.id == id {
			// The host stdin may be read-only. Prefer a stdout or stderr
			// descriptor for the output.
			if !isStdin && p.outIsStdin {
				p.out, p.outIsStdin = host, false
			}
			return p, nil
		}
	}
	master, slave, err := OpenPTY()
	if err != nil {
		return nil, err
	}
	p := &hostPTY{id: id, size: host, out: host, outIsStdin: isStdin, master: master, slave: slave, done: make(chan struct{})}
	r.ptys = append(r.ptys, p)
	if err := copyWinsize(host, master); err != nil {
		return nil, err
	}
	if !isStdin {
		// The host terminal converts the newline. Clear ONLCR on the new
		// slave only, so that the output has no extra carriage return.
		if err := clearOnlcr(slave); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// openWriter opens the terminal of host again for writing. Tests replace it.
var openWriter = func(host *os.File) (*os.File, error) {
	name := fmt.Sprintf("/proc/self/fd/%d", host.Fd())
	return os.OpenFile(name, os.O_WRONLY|unix.O_NOCTTY, 0)
}

// reopenForWrite gives the output of p a writable descriptor if the host
// stdin is its only descriptor and is read-only. A write to a read-only
// descriptor fails. It uses the new descriptor only if it is the same terminal.
// If this fails, p drops its output, so that the program does not block on a
// full pseudo-terminal.
func (r *Relay) reopenForWrite(p *hostPTY) {
	flags, err := unix.FcntlInt(p.out.Fd(), unix.F_GETFL, 0)
	if err != nil || flags&unix.O_ACCMODE != unix.O_RDONLY {
		return
	}
	p.out = nil
	w, err := openWriter(p.size)
	if err != nil {
		return
	}
	if id, err := unix.IoctlGetUint32(int(w.Fd()), unix.TIOCGDEV); err != nil || id != p.id {
		_ = w.Close()
		return
	}
	p.out, p.writer = w, w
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
		for _, p := range r.ptys {
			_ = copyWinsize(p.size, p.master) // fails after a hangup
		}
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

// copyWinsize copies the window size of the host terminal to the master. The
// master can be closed at any time, so the call reaches it only through
// SyscallConn, which holds the descriptor open during the call.
func copyWinsize(from, to *os.File) error {
	ws, err := unix.IoctlGetWinsize(int(from.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return err
	}
	conn, err := to.SyscallConn()
	if err != nil {
		return err
	}
	var ioctlErr error
	if err := conn.Control(func(fd uintptr) {
		ioctlErr = unix.IoctlSetWinsize(int(fd), unix.TIOCSWINSZ, ws)
	}); err != nil {
		return err
	}
	return ioctlErr
}

// copyOut copies the output of the pseudo-terminal to the host terminal. It
// stops when the master is closed, when it reports an error (EIO when all
// slaves are closed) or when its read deadline passes. If the host terminal
// reports EIO, it is closed, and the copier hangs up the master. Another write
// error ends the copier, but the master stays open and the program keeps its
// terminal. If out is nil, the copier reads and drops the output.
func (r *Relay) copyOut(p *hostPTY) {
	defer close(p.done)
	if p.writer != nil {
		defer p.writer.Close()
	}
	buf := make([]byte, 32*1024)
	for {
		n, err := p.master.Read(buf)
		if n > 0 && p.out != nil {
			if _, werr := p.out.Write(buf[:n]); werr != nil {
				if errors.Is(werr, unix.EIO) {
					p.hangup()
				}
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// waitOutput waits until every output copier ended or the time is over. The
// read deadline does not end a copier that blocks in a write to a paused host
// terminal. That copier stays in its goroutine and ends with the process. It
// owns its buffer, and the host terminal stays open.
func (r *Relay) waitOutput(deadline time.Time) {
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	for _, p := range r.ptys {
		select {
		case <-p.done:
		case <-timer.C:
			return
		}
	}
}

// copyIn copies host input to the master until the wake pipe is woken. It polls
// and does not block in read, so it can stop without a close of the host stdin.
// If the host terminal is closed (a hangup, the end of input or EIO), it hangs
// up the master of the terminal.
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
				r.input.hangup()
				return
			}
			continue
		}
		n, err := unix.Read(fd, buf)
		if err != nil {
			if errors.Is(err, unix.EINTR) || errors.Is(err, unix.EAGAIN) {
				continue
			}
			if errors.Is(err, unix.EIO) {
				r.input.hangup()
			}
			return
		}
		if n == 0 {
			r.input.hangup()
			return
		}
		if _, err := r.input.master.Write(buf[:n]); err != nil {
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

// InputRedirected reports whether stdin is not a terminal.
func (r *Relay) InputRedirected() bool { return r.in == nil }

// IsControlling reports whether the terminal on stdin is the controlling
// terminal of masen. If it is not, no shell can give the terminal back after a
// stop, because the shell works on another terminal or there is no shell.
func (r *Relay) IsControlling() bool {
	if r.in == nil {
		return false
	}
	_, err := unix.IoctlGetInt(int(r.in.Fd()), unix.TIOCGPGRP)
	return err == nil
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

// InputClosed reports whether the host terminal on stdin is closed. If it is,
// InputClosed hangs up the pseudo-terminal of the program. The copier finds a
// closed terminal only while it runs, so a caller that waits during a suspend
// uses this call.
func (r *Relay) InputClosed() bool {
	if r.in == nil {
		return false
	}
	fds := []unix.PollFd{{Fd: int32(r.in.Fd())}}
	if _, err := unix.Poll(fds, 0); err != nil || fds[0].Revents&(unix.POLLHUP|unix.POLLERR|unix.POLLNVAL) == 0 {
		return false
	}
	r.input.hangup()
	return true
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
	_ = copyWinsize(r.input.size, r.input.master)
	r.startInput()
	return nil
}

// stopInput ends the input copier and waits for it. A pending write to the
// master gets a deadline in the past: the program can have stopped reading, and
// the copier must not block. The input that it did not deliver is dropped.
func (r *Relay) stopInput() {
	r.wake.Wake()
	_ = r.input.master.SetWriteDeadline(time.Now())
	<-r.inDone
}

// startInput starts a new input copier, after stopInput.
func (r *Relay) startInput() {
	var b [1]byte
	_, _ = unix.Read(r.wake.Fd(), b[:]) // empty the wake pipe; it is non-blocking
	_ = r.input.master.SetWriteDeadline(time.Time{})
	r.inDone = make(chan struct{})
	go r.copyIn()
}

// Stop ends the relay and restores the terminal. It stops the copy and waits
// for the output to drain, for a maximum of 1.5 seconds. With terminal input,
// it then waits until 100 ms have passed, discards the pending host input and
// restores the terminal. Without terminal input, it does not wait more and
// leaves the queued input, also late replies of the terminal, for the next
// reader. It is safe to call more than once. Call it after the sandboxed
// program exited.
func (r *Relay) Stop() {
	r.stopOnce.Do(r.stop)
}

func (r *Relay) stop() {
	if len(r.ptys) == 0 {
		return
	}
	start := time.Now()
	// Stop host input first, without a close of the host stdin.
	if r.inDone != nil {
		// Stop never waits for a blocked write. The waits that follow are
		// bounded: inDone by the write deadline (the poll of the copier wakes
		// on the wake pipe) and the output copiers by the read deadline below.
		// The flush below drops undelivered input too.
		r.stopInput()
	}
	// Output that the program already wrote is still copied: when we close our
	// slave, the master reports EIO after the buffer is empty. The deadline
	// limits the wait if another process keeps the slave open. All terminals
	// have the same deadline, so the total wait stays bounded.
	for _, p := range r.ptys {
		_ = p.slave.Close()
		_ = p.master.SetReadDeadline(start.Add(drainTime))
	}
	r.waitOutput(start.Add(drainTime))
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
	for _, p := range r.ptys {
		_ = p.master.Close()
	}
	r.wake.Close()
	r.Restore()
}

// Restore puts the host terminal back in the state that it had before Start. It
// is idempotent and safe to call from any goroutine, also from a signal handler
// and a deferred recover.
func (r *Relay) Restore() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.raw {
		r.raw = false
		_ = xterm.Restore(int(r.in.Fd()), r.state)
	}
}

// closePTYs closes every pseudo-terminal that Start opened.
func (r *Relay) closePTYs() {
	for _, p := range r.ptys {
		_ = p.master.Close()
		_ = p.slave.Close()
		if p.writer != nil {
			_ = p.writer.Close()
		}
	}
}
