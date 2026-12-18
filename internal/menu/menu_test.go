package menu

import (
	"fmt"
	"reflect"
	"syscall"

	"bytes"
	"errors"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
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
		"↑/↓ move · Enter run · Esc cancel · masen --edit changes the list\r\n",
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
	long := []Item{
		{Name: "claude", Description: strings.Repeat("é", 100)},
		{Name: "日本語日本語日本語日本語日本語"},
		{Name: "ascii", Description: strings.Repeat("x", 100)},
	}
	for _, width := range []int{1, 2, 5, 20, 21} {
		_, drawing, err := runKeys(t, long, width, 0, false, enter)
		if err != nil {
			t.Fatal(err)
		}
		drawing = drawing[:strings.Index(drawing, "\x1b[4A")]
		for _, line := range strings.Split(drawing, "\r\n") {
			line = strings.TrimPrefix(line, "\r\x1b[K")
			cols := 0
			for _, r := range line {
				cols += runeColumns(r)
			}
			if cols > max(width-1, 0) {
				t.Errorf("width %d: line of %d columns: %q", width, cols, line)
			}
		}
	}
	_, drawing, _ := runKeys(t, long, 20, 0, false, enter)
	if !strings.Contains(drawing, "[x] claude  ééé\r\n") {
		t.Errorf("row not cut by columns: %q", drawing)
	}
}

func TestRefusalIsQuotedInTheReadme(t *testing.T) {
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"masen: " + ErrDoesNotFit.Error(), footer} {
		if !strings.Contains(string(readme), want) {
			t.Errorf("README does not quote %q", want)
		}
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

// openPty returns a pseudo-terminal pair of the given size.
func openPty(t *testing.T, rows, cols uint16) (master, slave *os.File) {
	t.Helper()
	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pseudo-terminal: %v", err)
	}
	master = os.NewFile(uintptr(fd), "ptmx")
	n, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	slave, err = os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { master.Close(); slave.Close() })
	ws := &unix.Winsize{Row: rows, Col: cols}
	if err := unix.IoctlSetWinsize(int(slave.Fd()), unix.TIOCSWINSZ, ws); err != nil {
		t.Fatal(err)
	}
	return master, slave
}

func TestHeightBoundary(t *testing.T) {
	// Three rows and the footer are four lines, which need a screen of five.
	for _, tc := range []struct {
		height uint16
		fits   bool
	}{{4, false}, {5, true}} {
		master, slave := openPty(t, tc.height, 80)
		before, err := term.GetState(int(slave.Fd()))
		if err != nil {
			t.Fatal(err)
		}
		master.WriteString(enter) // lets a menu that was wrongly shown return
		_, err = Choose(slave, slave, items)
		if got := errors.Is(err, ErrDoesNotFit); got == tc.fits {
			t.Errorf("height %d: err = %v, fits = %v", tc.height, err, tc.fits)
		}
		after, _ := term.GetState(int(slave.Fd()))
		if !reflect.DeepEqual(before, after) {
			t.Errorf("height %d: terminal settings changed", tc.height)
		}
	}
}
