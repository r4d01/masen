// Package menu lets the user pick one entrypoint from a list on the terminal.
package menu

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"github.com/r4d01/masen/internal/summary"
)

// ErrCancelled is returned when the user presses Esc or Ctrl-C, or when the
// input ends before a choice.
var ErrCancelled = errors.New("cancelled")

// Item is one row of the menu.
type Item struct {
	Name        string
	Description string
}

// Interrupted is returned when a signal arrived while the menu was shown. The
// menu clears itself and restores the terminal before it returns.
type Interrupted struct {
	Signal os.Signal
}

func (e Interrupted) Error() string { return "interrupted by " + e.Signal.String() }

// errWoken is what run returns when a byte arrives on its wake pipe.
var errWoken = errors.New("woken")

// ErrDoesNotFit is returned, before the terminal changes mode, when the rows
// and the footer are taller than the screen, or when the screen is too narrow
// to show a complete name. A cut name can look the same as another name, so
// masen never shows a menu with a cut name.
var ErrDoesNotFit = errors.New("the entrypoint menu does not fit the terminal; use --entrypoint NAME or give a program")

const (
	footer      = "↑/↓ move · Enter run · Esc cancel · masen --edit changes the list"
	shortFooter = "↑/↓  Enter run  Esc cancel"
)

// footerFor returns the footer that fits the width. When no footer fits, the
// short footer is cut.
func footerFor(width int) string {
	if cut(footer, width) == footer {
		return footer
	}
	return shortFooter
}

// row returns the text of a row before it is cut. The description follows the
// name, so cutting the row cuts the description first.
func row(mark string, it Item) string {
	line := mark + " " + summary.Escape(it.Name)
	if d := firstLine(it.Description); d != "" {
		line += "  " + summary.Escape(d)
	}
	return line
}

// Choose shows the menu on out, reads keys from in with the terminal in raw mode
// and returns the index of the chosen item. Both files must be terminals. Choose
// clears the menu before it returns. SIGINT, SIGTERM, SIGHUP and SIGQUIT end the
// menu with Interrupted. Ctrl-C typed as a key is a cancel.
func Choose(in, out *os.File, items []Item) (int, error) {
	// Zero columns mean that the width is unknown, and zero rows mean that the
	// height is unknown. Then there is no cutting and no height check.
	width := 0
	if w, h, err := term.GetSize(int(out.Fd())); err == nil {
		// Every line ends in a newline, so the newline of the footer must not scroll
		// the screen.
		if h > 0 && len(items)+1 > h-1 {
			return 0, ErrDoesNotFit
		}
		for _, it := range items {
			label := "[x] " + summary.Escape(it.Name)
			if cut(label, w) != label {
				return 0, ErrDoesNotFit
			}
		}
		width = w
	}
	wake, wakeW, err := os.Pipe()
	if err != nil {
		return 0, err
	}
	defer wake.Close()
	defer wakeW.Close()
	// Subscribe before raw mode, so that no signal can find the terminal raw and
	// the default action running.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, unix.SIGINT, unix.SIGTERM, unix.SIGHUP, unix.SIGQUIT)
	defer signal.Stop(signals)
	got := make(chan os.Signal, 1) // filled before wake is written
	stopped := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		select {
		case sig := <-signals:
			got <- sig
			wakeW.Write([]byte{1})
		case <-stopped:
		}
	}()
	defer func() { close(stopped); <-done }() // runs before the pipe is closed

	state, err := term.MakeRaw(int(in.Fd()))
	if err != nil {
		return 0, err
	}
	defer term.Restore(int(in.Fd()), state)
	i, err := run(in, wake, out, items, width)
	if errors.Is(err, errWoken) {
		return 0, Interrupted{Signal: <-got}
	}
	return i, err
}

// escWait is how long a lone Esc waits for the rest of a key sequence.
const escWait = 50 * time.Millisecond

// run is Choose without the terminal mode, so that tests can script the keys. It
// waits on in and on wake with poll. It reads in only when in is readable, so
// nothing is left reading in when run returns. A byte on wake ends the menu with
// errWoken.
func run(in, wake *os.File, out io.Writer, items []Item, width int) (int, error) {
	if len(items) == 0 {
		return 0, errors.New("menu: no items")
	}
	cur := 0
	draw(out, items, cur, width, false)
	defer erase(out, len(items)+1)
	var pending []byte // bytes read but not yet understood
	// One byte at a time, so that the bytes after Enter stay in the kernel for
	// the program that the user selects.
	buf := make([]byte, 1)
	for {
		for len(pending) > 0 {
			key, n := parseKey(pending)
			if n == 0 {
				break
			}
			pending = pending[n:]
			switch key {
			case keyEnter:
				return cur, nil
			case keyCancel:
				return 0, ErrCancelled
			case keyUp:
				cur = (cur + len(items) - 1) % len(items)
				draw(out, items, cur, width, true)
			case keyDown:
				cur = (cur + 1) % len(items)
				draw(out, items, cur, width, true)
			}
		}
		// A lone Esc is a cancel unless more bytes follow soon.
		timeout := -1
		if len(pending) > 0 {
			timeout = int(escWait / time.Millisecond)
		}
		ready, err := waitReadable(in, wake, timeout)
		if err != nil {
			return 0, err
		}
		switch {
		case ready == waitWake:
			return 0, errWoken
		case ready == waitTimeout:
			return 0, ErrCancelled // pending holds an unfinished Esc sequence
		}
		n, err := in.Read(buf)
		pending = append(pending, buf[:n]...)
		if err != nil && n == 0 {
			return 0, ErrCancelled
		}
	}
}

type key int

const (
	keyNone key = iota
	keyEnter
	keyCancel
	keyUp
	keyDown
)

// parseKey reads one key from the start of b and returns it with the number of
// bytes that it used. It returns 0 bytes when b is the start of an escape
// sequence that is not complete.
func parseKey(b []byte) (key, int) {
	switch b[0] {
	case '\r', '\n':
		return keyEnter, 1
	case 3:
		return keyCancel, 1
	case 0x1b:
		if len(b) < 3 {
			return keyNone, 0
		}
		switch b[1] {
		case 'O': // SS3: ESC O A
			return arrow(b[2]), 3
		case '[': // CSI: ESC [ parameters final
			for i := 2; i < len(b); i++ {
				if b[i] >= 0x40 && b[i] <= 0x7e {
					return arrow(b[i]), i + 1
				}
			}
			return keyNone, 0
		}
		return keyNone, 2 // any other Esc pair is ignored
	}
	return keyNone, 1
}

func arrow(final byte) key {
	switch final {
	case 'A':
		return keyUp
	case 'B':
		return keyDown
	}
	return keyNone
}

type waitResult int

const (
	waitInput waitResult = iota
	waitWake
	waitTimeout
)

// waitReadable blocks until in is readable, wake is readable or timeout
// milliseconds pass (negative means no limit). Wake wins when both are ready.
func waitReadable(in, wake *os.File, timeout int) (waitResult, error) {
	fds := []unix.PollFd{
		{Fd: int32(in.Fd()), Events: unix.POLLIN},
		{Fd: int32(wake.Fd()), Events: unix.POLLIN},
	}
	for {
		n, err := unix.Poll(fds, timeout)
		switch {
		case errors.Is(err, unix.EINTR):
			continue
		case err != nil:
			return 0, err
		case fds[1].Revents != 0:
			return waitWake, nil
		case n == 0:
			return waitTimeout, nil
		}
		return waitInput, nil
	}
}

// cut shortens s to at most width-1 columns (0 means no limit). Then every row
// takes exactly one screen line and the cursor moves back by the number of rows.
// An ASCII character takes one column and any other character takes two, so wide
// characters are never counted too low.
func cut(s string, width int) string {
	if width <= 0 {
		return s
	}
	cols := 0
	for i, r := range s {
		cols += runeColumns(r)
		if cols > width-1 {
			return s[:i]
		}
	}
	return s
}

func runeColumns(r rune) int {
	if r < 0x80 {
		return 1
	}
	return 2
}

// draw writes the rows and the footer. With redraw, it first moves the cursor
// back to the top of the previous drawing. Lines end in \r\n because raw mode
// does not translate newlines.
func draw(out io.Writer, items []Item, cur, width int, redraw bool) {
	var b strings.Builder
	if redraw {
		fmt.Fprintf(&b, "\x1b[%dA", len(items)+1)
	}
	for i, it := range items {
		mark := "[ ]"
		if i == cur {
			mark = "[x]"
		}
		b.WriteString("\r\x1b[K" + cut(row(mark, it), width) + "\r\n")
	}
	b.WriteString("\r\x1b[K" + cut(footerFor(width), width) + "\r\n")
	io.WriteString(out, b.String())
}

// erase removes the drawing and leaves the cursor where it started.
func erase(out io.Writer, lines int) {
	fmt.Fprintf(out, "\x1b[%dA\r\x1b[J", lines)
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return strings.TrimSpace(line)
}
