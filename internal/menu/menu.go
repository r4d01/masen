// Package menu lets the user pick one entrypoint from a list on the terminal.
package menu

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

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

const footer = "run `masen --edit` to edit the entrypoints."

// Choose shows the menu on out, reads keys from in with the terminal in raw
// mode and returns the index of the chosen item. Both files must be
// terminals. The menu is cleared before Choose returns.
func Choose(in, out *os.File, items []Item) (int, error) {
	state, err := term.MakeRaw(int(in.Fd()))
	if err != nil {
		return 0, err
	}
	defer term.Restore(int(in.Fd()), state)
	width := 0 // no cutting when the size is unknown
	if w, _, err := term.GetSize(int(out.Fd())); err == nil {
		width = w
	}
	return run(in, out, items, width)
}

// run is Choose without the terminal mode, so tests can script the keys.
func run(in io.Reader, out io.Writer, items []Item, width int) (int, error) {
	if len(items) == 0 {
		return 0, errors.New("menu: no items")
	}
	cur := 0
	draw(out, items, cur, width, false)
	defer erase(out, len(items)+1)
	buf := make([]byte, 16)
	for {
		n, err := in.Read(buf)
		for i := 0; i < n; {
			switch {
			case buf[i] == '\r' || buf[i] == '\n':
				return cur, nil
			case buf[i] == 3:
				return 0, ErrCancelled
			case buf[i] == 0x1b && i+2 < n && (buf[i+1] == '[' || buf[i+1] == 'O'):
				switch buf[i+2] {
				case 'A':
					cur = (cur + len(items) - 1) % len(items)
				case 'B':
					cur = (cur + 1) % len(items)
				}
				i += 3
				draw(out, items, cur, width, true)
				continue
			case buf[i] == 0x1b:
				return 0, ErrCancelled
			}
			i++
		}
		if err != nil {
			return 0, ErrCancelled
		}
	}
}

// cut shortens s to at most width-1 runes (0 means no limit), so that every
// row takes exactly one screen line and the cursor moves back by row count.
func cut(s string, width int) string {
	if width <= 0 {
		return s
	}
	if r := []rune(s); len(r) > width-1 {
		return string(r[:max(width-1, 0)])
	}
	return s
}

// draw writes the rows and the footer. With redraw it first moves the cursor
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
		line := mark + " " + summary.Escape(it.Name)
		if d := firstLine(it.Description); d != "" {
			line += "  " + summary.Escape(d)
		}
		b.WriteString("\r\x1b[K" + cut(line, width) + "\r\n")
	}
	b.WriteString("\r\x1b[K" + cut(footer, width) + "\r\n")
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
