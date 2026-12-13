package menu

import (
	"fmt"
	"strings"
)

// state is the cursor and the selected rows.
type state struct {
	cursor   int
	selected []bool
}

func newState(n int) state { return state{selected: make([]bool, n)} }

// apply changes the state for a key. Up on the first row and Down on the last
// row stay put. Space does nothing in Single mode.
func (s *state) apply(k Key, mode Mode) {
	switch k {
	case KeyUp:
		if s.cursor > 0 {
			s.cursor--
		}
	case KeyDown:
		if s.cursor < len(s.selected)-1 {
			s.cursor++
		}
	case KeySpace:
		if mode == Checkbox && s.cursor < len(s.selected) {
			s.selected[s.cursor] = !s.selected[s.cursor]
		}
	}
}

// result returns what Enter selects: the checked rows in row order in
// Checkbox mode, exactly the cursor row in Single mode.
func (s state) result(mode Mode) []int {
	if mode == Single {
		return []int{s.cursor}
	}
	return s.indexes()
}

// indexes returns the selected rows in row order.
func (s state) indexes() []int {
	var out []int
	for i, on := range s.selected {
		if on {
			out = append(out, i)
		}
	}
	return out
}

// cut shortens line to a prefix of whole runes no wider than width − 1
// columns, so it never wraps. A printable ASCII character counts as 1 column
// and every other rune as 2 (wide characters take 2; counting narrow ones as
// 2 only cuts a little early).
func cut(line string, width int) string {
	max := width - 1
	cols := 0
	for i, r := range line {
		w := 2
		if r >= 0x20 && r <= 0x7e {
			w = 1
		}
		if cols+w > max {
			return line[:i]
		}
		cols += w
	}
	return line
}

// up moves to the start of the line n lines above; n is at least 2 (a title
// line and a row).
func up(n int) string { return fmt.Sprintf("\r\x1b[%dA", n) }

// lines is the number of lines of a frame: the title lines plus the rows.
func lines(title string, nrows int) int { return strings.Count(title, "\n") + 1 + nrows }

// frameOpts are the drawing settings of frame.
type frameOpts struct {
	mode   Mode
	width  int
	color  bool
	redraw bool // move up over the previous frame first
}

// frame is the whole drawing as one string. With opts.redraw, it begins by
// moving up over the previous frame. The title may hold several lines. Each line is
// cut to the width, erased to its end and followed by "\r\n" because raw mode
// turns output processing off.
func frame(title string, rows []string, st state, opts frameOpts) string {
	var b strings.Builder
	if opts.redraw {
		b.WriteString(up(lines(title, len(rows))))
	}
	for _, t := range strings.Split(title, "\n") {
		b.WriteString(cut(t, opts.width) + "\x1b[K\r\n")
	}
	for i, row := range rows {
		mark := " "
		if i == st.cursor {
			mark = ">"
		}
		text := mark + " " + row
		if opts.mode == Checkbox {
			box := "[ ]"
			if st.selected[i] {
				box = "[x]"
			}
			text = mark + " " + box + " " + row
		}
		line := cut(text, opts.width)
		if i == st.cursor && opts.color {
			line = "\x1b[7m" + line + "\x1b[0m"
		}
		b.WriteString(line + "\x1b[K\r\n")
	}
	return b.String()
}

// erase removes a drawn frame of n lines and leaves the cursor on its first line.
func erase(n int) string {
	return up(n) + strings.Repeat("\x1b[K\n", n) + up(n)
}
