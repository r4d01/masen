package menu

import (
	"fmt"
	"strings"
)

const hint = "Start from (arrows move, Space selects, Enter confirms, Esc cancels):"

// state is the cursor and the selected rows.
type state struct {
	cursor   int
	selected []bool
}

func newState(n int) state { return state{selected: make([]bool, n)} }

// apply changes the state for a key. Up on the first row and Down on the last
// row stay put.
func (s *state) apply(k Key) {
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
		if s.cursor < len(s.selected) {
			s.selected[s.cursor] = !s.selected[s.cursor]
		}
	}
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

// cut shortens line to width − 1 runes, so it never wraps.
func cut(line string, width int) string {
	max := width - 1
	if max <= 0 {
		return ""
	}
	r := []rune(line)
	if len(r) <= max {
		return line
	}
	return string(r[:max])
}

// up moves to the start of the line n lines above; n is at least 2 (the title
// and the hint).
func up(n int) string { return fmt.Sprintf("\r\x1b[%dA", n) }

// frame is the whole drawing as one string. Unless first, it begins by moving
// up over the previous frame. Each line is erased to its end and followed by
// "\r\n" because raw mode turns output processing off.
func frame(title string, rows []string, st state, width int, color bool, first bool) string {
	var b strings.Builder
	if !first {
		b.WriteString(up(len(rows) + 2))
	}
	b.WriteString(cut(title, width) + "\x1b[K\r\n")
	b.WriteString(cut(hint, width) + "\x1b[K\r\n")
	for i, row := range rows {
		mark, box := " ", "[ ]"
		if i == st.cursor {
			mark = ">"
		}
		if st.selected[i] {
			box = "[x]"
		}
		line := cut(mark+" "+box+" "+row, width)
		if i == st.cursor && color {
			line = "\x1b[7m" + line + "\x1b[0m"
		}
		b.WriteString(line + "\x1b[K\r\n")
	}
	return b.String()
}

// erase removes a drawn frame and leaves the cursor on its first line.
func erase(nrows int) string {
	n := nrows + 2
	return up(n) + strings.Repeat("\x1b[K\n", n) + up(n)
}

// finalLine is the line that replaces the menu: the first word of each
// selected row, comma-separated.
func finalLine(rows []string, selected []int) string {
	if len(selected) == 0 {
		return "masen: starting from the empty template"
	}
	names := make([]string, len(selected))
	for i, idx := range selected {
		if f := strings.Fields(rows[idx]); len(f) > 0 {
			names[i] = f[0]
		}
	}
	return "masen: starting from " + strings.Join(names, ", ")
}
