package menu

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

var items = []Item{
	{Name: "claude", Description: "Claude Code\nsecond line"},
	{Name: "vscode"},
	{Name: "evil", Description: "a\x1b[2Jb\u202e"},
}

const (
	up    = "\x1b[A"
	down  = "\x1b[B"
	enter = "\r"
)

func pick(keys string) (int, string, error) {
	var out bytes.Buffer
	i, err := run(strings.NewReader(keys), &out, items, 0)
	return i, out.String(), err
}

func TestKeys(t *testing.T) {
	for _, tc := range []struct {
		name, keys string
		want       int
	}{
		{"enter first", enter, 0},
		{"down", down + enter, 1},
		{"down twice", down + down + enter, 2},
		{"down wraps", down + down + down + enter, 0},
		{"up wraps", up + enter, 2},
		{"SS3 arrows", "\x1bOB" + enter, 1},
		{"newline", down + "\n", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := pick(tc.keys)
			if err != nil || got != tc.want {
				t.Fatalf("got %d, %v; want %d", got, err, tc.want)
			}
		})
	}
}

func TestCancel(t *testing.T) {
	for name, keys := range map[string]string{"esc": "\x1b", "ctrl-c": "\x03", "eof": "", "eof after move": down} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := pick(keys); !errors.Is(err, ErrCancelled) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestDrawing(t *testing.T) {
	_, out, _ := pick(down + enter)
	first := out[:strings.Index(out, "\x1b[4A")]
	for _, want := range []string{
		"[x] claude  Claude Code\r\n",
		"[ ] vscode\r\n",
		"run `masen --edit` to edit the entrypoints.\r\n",
	} {
		if !strings.Contains(first, want) {
			t.Errorf("first drawing lacks %q:\n%q", want, first)
		}
	}
	if strings.Contains(out, "second line") {
		t.Error("only the first description line may be shown")
	}
	if !strings.Contains(out, "[ ] claude") || !strings.Contains(out, "[x] vscode") {
		t.Errorf("no redraw after Down:\n%q", out)
	}
}

func TestEscapesControlCharacters(t *testing.T) {
	_, out, _ := pick(enter)
	if strings.Contains(out, "a\x1b[2J") || strings.Contains(out, "\u202e") {
		t.Errorf("control characters reached the terminal: %q", out)
	}
	if !strings.Contains(out, `a\x1b[2Jb\u{202e}`) {
		t.Errorf("escaped description missing: %q", out)
	}
}

func TestClearsItself(t *testing.T) {
	_, out, _ := pick(enter)
	if !strings.HasSuffix(out, "\x1b[4A\r\x1b[J") {
		t.Errorf("menu not cleared at the end: %q", out)
	}
	_, out, _ = pick("\x03")
	if !strings.HasSuffix(out, "\x1b[4A\r\x1b[J") {
		t.Errorf("cancelled menu not cleared: %q", out)
	}
}

func TestNoItems(t *testing.T) {
	if _, err := run(strings.NewReader(enter), &bytes.Buffer{}, nil, 0); err == nil {
		t.Fatal("want an error")
	}
}

func TestRowsAreCutToTheWidth(t *testing.T) {
	long := []Item{{Name: "claude", Description: strings.Repeat("é", 100)}, {Name: "b"}}
	var out bytes.Buffer
	if _, err := run(strings.NewReader(enter), &out, long, 20); err != nil {
		t.Fatal(err)
	}
	drawing := out.String()
	drawing = drawing[:strings.Index(drawing, "\x1b[3A")]
	for _, line := range strings.Split(drawing, "\r\n") {
		line = strings.TrimPrefix(line, "\r\x1b[K")
		if n := len([]rune(line)); n > 19 {
			t.Errorf("line of %d runes exceeds the width: %q", n, line)
		}
	}
	if !strings.Contains(drawing, "[x] claude  ééé") {
		t.Errorf("row not cut by runes: %q", drawing)
	}
}
