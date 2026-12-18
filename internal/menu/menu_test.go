package menu

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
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

// runKeys runs the menu on pipes. It writes each chunk to stdin, waits gap
// after each one, then closes stdin (end of input). Wake is written after the
// chunks when wake is true.
func runKeys(t *testing.T, items []Item, width int, gap time.Duration, wake bool, chunks ...string) (int, string, error) {
	t.Helper()
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	wakeR, wakeW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { inR.Close(); wakeR.Close(); wakeW.Close() })
	go func() {
		defer inW.Close()
		for _, c := range chunks {
			inW.WriteString(c)
			time.Sleep(gap)
		}
		if wake {
			wakeW.Write([]byte{1})
			time.Sleep(time.Hour) // keep stdin open: only wake may end the menu
		}
	}()
	var out bytes.Buffer
	i, err := run(inR, wakeR, &out, items, width)
	return i, out.String(), err
}

func pick(t *testing.T, keys string) (int, string, error) {
	return runKeys(t, items, 0, 0, false, keys)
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
			got, _, err := pick(t, tc.keys)
			if err != nil || got != tc.want {
				t.Fatalf("got %d, %v; want %d", got, err, tc.want)
			}
		})
	}
}

func TestCancel(t *testing.T) {
	for name, keys := range map[string]string{"esc": "\x1b", "ctrl-c": "\x03", "eof": "", "eof after move": down} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := pick(t, keys); !errors.Is(err, ErrCancelled) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestDrawing(t *testing.T) {
	_, out, _ := pick(t, down+enter)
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
	_, out, _ := pick(t, enter)
	if strings.Contains(out, "a\x1b[2J") || strings.Contains(out, "\u202e") {
		t.Errorf("control characters reached the terminal: %q", out)
	}
	if !strings.Contains(out, `a\x1b[2Jb\u{202e}`) {
		t.Errorf("escaped description missing: %q", out)
	}
}

func TestClearsItself(t *testing.T) {
	_, out, _ := pick(t, enter)
	if !strings.HasSuffix(out, "\x1b[4A\r\x1b[J") {
		t.Errorf("menu not cleared at the end: %q", out)
	}
	_, out, _ = pick(t, "\x03")
	if !strings.HasSuffix(out, "\x1b[4A\r\x1b[J") {
		t.Errorf("cancelled menu not cleared: %q", out)
	}
}

func TestNoItems(t *testing.T) {
	if _, _, err := runKeys(t, nil, 0, 0, false, enter); err == nil {
		t.Fatal("want an error")
	}
}

func TestRowsAreCutToTheWidth(t *testing.T) {
	long := []Item{{Name: "claude", Description: strings.Repeat("é", 100)}, {Name: "b"}}
	_, drawing, err := runKeys(t, long, 20, 0, false, enter)
	if err != nil {
		t.Fatal(err)
	}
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

func TestKeysArriveInPieces(t *testing.T) {
	gap := 15 * time.Millisecond // shorter than the Esc wait
	for name, chunks := range map[string][]string{
		"esc then [B":     {"\x1b", "[B", enter},
		"esc [ then B":    {"\x1b[", "B", enter},
		"esc O then B":    {"\x1b", "OB", enter},
		"CSI with params": {"\x1b[1;", "2B", enter},
	} {
		t.Run(name, func(t *testing.T) {
			got, _, err := runKeys(t, items, 0, gap, false, chunks...)
			if err != nil || got != 1 {
				t.Fatalf("got %d, %v; want 1", got, err)
			}
		})
	}
}

func TestLoneEscCancelsAfterTheWait(t *testing.T) {
	start := time.Now()
	// stdin stays open after the Esc, so only the timeout can end the menu.
	_, _, err := runKeys(t, items, 0, time.Hour, false, "\x1b")
	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("err = %v", err)
	}
	if d := time.Since(start); d < escWait {
		t.Errorf("cancelled after %v, before the %v wait", d, escWait)
	}
}

func TestWakeCancelsWhileIdle(t *testing.T) {
	if _, _, err := runKeys(t, items, 0, 0, true); !errors.Is(err, ErrCancelled) {
		t.Fatalf("err = %v", err)
	}
}
