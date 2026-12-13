// Package menu shows the terminal menus of --edit and --init: a checkbox menu
// (several rows) and a single-choice menu (exactly one row).
//
// It knows nothing about profiles: it shows rows and returns the selected
// indexes. At the end it erases its lines and leaves the cursor at the start
// of the first one; it writes nothing else, so the caller reports the choice.
//
// Run owns the terminal while it runs: it sets raw mode and always restores
// it, also on an error or a panic. Only SIGKILL can leave the terminal raw.
package menu

import (
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// Mode is the kind of menu.
type Mode int

const (
	// Checkbox lets Space toggle rows; Enter returns the toggled rows.
	Checkbox Mode = iota
	// Single has no boxes and ignores Space; Enter returns the cursor row.
	// Rows must not be empty.
	Single
)

// Result is the outcome of Run.
type Result struct {
	Selected  []int     // selected rows, in row order
	Cancelled bool      // Esc, Ctrl-C, Ctrl-\, Ctrl-D or end of input
	Signal    os.Signal // a value received on the signals channel
}

const escTimeoutMS = 100

// Options is what Run shows and listens for.
type Options struct {
	Mode    Mode             // zero value: Checkbox
	Title   string           // may hold several lines and carries the key help
	Rows    []string         // one per row
	Color   bool             // draw with colors
	Signals <-chan os.Signal // a value ends the menu; nil: no signal wakes it
}

// Run shows the menu on out and reads keys from in. Both are normally the
// terminal. A value on opts.Signals ends the menu with Result.Signal set. The
// terminal is restored before Run returns. An error means the terminal
// failed; end of input is not an error but a cancel. The title may hold
// several lines; Run draws no help line of its own, so the caller's title
// carries the key help.
func Run(in, out *os.File, opts Options) (res Result, err error) {
	infd := int(in.Fd())
	saved, err := term.MakeRaw(infd)
	if err != nil {
		return Result{}, err
	}
	defer func() {
		// Keys typed ahead must not reach the editor as commands.
		_ = unix.IoctlSetInt(infd, unix.TCFLSH, unix.TCIFLUSH)
		_ = term.Restore(infd, saved)
	}()

	wake, err := newWakePipe()
	if err != nil {
		return Result{}, err
	}
	got := make(chan os.Signal, 1)
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		select {
		case s, ok := <-opts.Signals:
			if !ok {
				return
			}
			got <- s
			wake.Wake()
		case <-done:
		}
	}()
	defer func() {
		close(done)
		<-stopped
		wake.Close()
	}()

	st := newState(len(opts.Rows))
	width := func() int {
		if w, _, err := term.GetSize(int(out.Fd())); err == nil && w > 0 {
			return w
		}
		return 80
	}
	if _, err := out.WriteString(frame(opts.Title, opts.Rows, st, frameOpts{mode: opts.Mode, width: width(), color: opts.Color})); err != nil {
		return Result{}, err
	}
	finish := func() error {
		_, err := out.WriteString(erase(lines(opts.Title, len(opts.Rows))))
		return err
	}

	var dec Decoder
	fds := []unix.PollFd{{Fd: int32(infd), Events: unix.POLLIN}, {Fd: int32(wake.Fd()), Events: unix.POLLIN}}
	buf := make([]byte, 32)
	for {
		timeout := -1
		if dec.Pending() {
			timeout = escTimeoutMS
		}
		fds[0].Revents, fds[1].Revents = 0, 0
		n, err := unix.Poll(fds, timeout)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return Result{}, err
		}

		var keys []Key
		eof := false
		switch {
		case fds[1].Revents != 0:
			s := <-got
			return Result{Signal: s}, finish()
		case n == 0:
			if k, ok := dec.Timeout(); ok {
				keys = append(keys, k)
			}
		case fds[0].Revents&(unix.POLLIN|unix.POLLHUP|unix.POLLERR) != 0:
			m, err := unix.Read(infd, buf)
			switch {
			case errors.Is(err, unix.EINTR) || errors.Is(err, unix.EAGAIN):
			case errors.Is(err, unix.EIO) || (err == nil && m == 0):
				// The other end of a pseudo-terminal closed, or end of file.
				eof = true
			case err != nil:
				return Result{}, fmt.Errorf("read: %w", err)
			}
			for _, b := range buf[:max(m, 0)] {
				if k, ok := dec.Feed(b); ok {
					keys = append(keys, k)
				}
			}
		case fds[0].Revents&unix.POLLNVAL != 0:
			return Result{}, io.ErrClosedPipe
		}

		for _, k := range keys {
			switch k {
			case KeyEnter:
				sel := st.result(opts.Mode)
				return Result{Selected: sel}, finish()
			case KeyEsc, KeyCancel:
				return Result{Cancelled: true}, finish()
			}
			st.apply(k, opts.Mode)
			if _, err := out.WriteString(frame(opts.Title, opts.Rows, st, frameOpts{mode: opts.Mode, width: width(), color: opts.Color, redraw: true})); err != nil {
				return Result{}, err
			}
		}
		if eof {
			// The terminal is gone, so a failed erase is expected.
			_ = finish()
			return Result{Cancelled: true}, nil
		}
	}
}
