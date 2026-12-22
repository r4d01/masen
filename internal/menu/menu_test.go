package menu

import (
	"bufio"
	"fmt"
	"io"
	"os/exec"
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

type inputEnd int

const (
	sendEOF  inputEnd = iota // close stdin after the chunks
	keepOpen                 // leave stdin open until cleanup
	sendWake                 // write the wake byte and leave stdin open
)

// runKeys runs the menu on pipes. It writes each chunk to stdin, waits gap
// between the chunks, then ends the input as end says.
func runKeys(t *testing.T, items []Item, width int, gap time.Duration, end inputEnd, chunks ...string) (int, string, error) {
	t.Helper()
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	wakeR, wakeW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	t.Cleanup(func() {
		inR.Close()
		wakeR.Close()
		<-done
		if end != sendEOF {
			inW.Close()
		}
		wakeW.Close()
	})
	go func() {
		defer close(done)
		if end == sendEOF {
			defer inW.Close()
		}
		for i, c := range chunks {
			if i > 0 {
				time.Sleep(gap)
			}
			if _, err := inW.WriteString(c); err != nil {
				return
			}
		}
		if end == sendWake {
			wakeW.Write([]byte{1})
		}
	}()
	var out bytes.Buffer
	i, err := run(inR, wakeR, &out, items, width)
	return i, out.String(), err
}

func pick(t *testing.T, keys string) (int, string, error) {
	return runKeys(t, items, 0, 0, sendEOF, keys)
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
	if _, _, err := runKeys(t, nil, 0, 0, sendEOF, enter); err == nil {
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
		_, drawing, err := runKeys(t, long, width, 0, sendEOF, enter)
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
	_, drawing, _ := runKeys(t, long, 20, 0, sendEOF, enter)
	if !strings.Contains(drawing, "[x] claude  ééé\r\n") {
		t.Errorf("row not cut by columns: %q", drawing)
	}
}

func TestRefusalIsQuotedInTheManual(t *testing.T) {
	page, err := os.ReadFile("../../manual/entrypoints.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"masen: " + ErrDoesNotFit.Error(), footer, shortFooter} {
		if !strings.Contains(string(page), want) {
			t.Errorf("manual/entrypoints.md does not quote %q", want)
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
			got, _, err := runKeys(t, items, 0, gap, sendEOF, chunks...)
			if err != nil || got != 1 {
				t.Fatalf("got %d, %v; want 1", got, err)
			}
		})
	}
}

func TestLoneEscCancelsAfterTheWait(t *testing.T) {
	start := time.Now()
	// stdin stays open after the Esc, so only the timeout can end the menu.
	_, _, err := runKeys(t, items, 0, 0, keepOpen, "\x1b")
	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("err = %v", err)
	}
	if d := time.Since(start); d < escWait {
		t.Errorf("cancelled after %v, before the %v wait", d, escWait)
	}
}

func TestWakeEndsTheMenuWhileIdle(t *testing.T) {
	if _, _, err := runKeys(t, items, 0, 0, sendWake); !errors.Is(err, errWoken) {
		t.Fatalf("err = %v", err)
	}
}

// openPty returns a pseudo-terminal pair of the given size.
func openPty(t *testing.T, rows, cols uint16) (master, slave *os.File) {
	t.Helper()
	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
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
	slave, err = os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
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
	// Three rows and the footer make four lines, and they need a screen of five
	// lines. Zero rows mean an unknown height, so the menu shows.
	for _, tc := range []struct {
		height uint16
		fits   bool
	}{{0, true}, {4, false}, {5, true}} {
		master, slave := openPty(t, tc.height, 80)
		before, err := term.GetState(int(slave.Fd()))
		if err != nil {
			t.Fatal(err)
		}
		master.WriteString(down + enter) // lets a menu that is shown in error return
		i, err := Choose(slave, slave, items)
		if got := errors.Is(err, ErrDoesNotFit); got == tc.fits {
			t.Errorf("height %d: err = %v, fits = %v", tc.height, err, tc.fits)
		}
		if tc.fits && (err != nil || i != 1) {
			t.Errorf("height %d: chose %d, err = %v; want 1", tc.height, i, err)
		}
		after, _ := term.GetState(int(slave.Fd()))
		if !reflect.DeepEqual(before, after) {
			t.Errorf("height %d: terminal settings changed", tc.height)
		}
	}
}

// TestHelperChoose is the program that the terminal tests start. It shows the
// menu on its stdin and stderr, prints how the menu ended, then reads one byte
// of stdin to show that the menu left no byte.
func TestHelperChoose(t *testing.T) {
	if os.Getenv("MENU_HELPER") == "" {
		t.Skip("only runs as a subprocess of the terminal tests")
	}
	i, err := Choose(os.Stdin, os.Stderr, items)
	var intr Interrupted
	switch {
	case errors.As(err, &intr):
		fmt.Printf("interrupted %v\n", intr.Signal)
	case errors.Is(err, ErrCancelled):
		fmt.Println("cancelled")
	case err != nil:
		fmt.Println("error", err)
	default:
		fmt.Println("chose", i)
	}
	b := make([]byte, 1)
	os.Stdin.Read(b)
	fmt.Printf("next byte %q\n", b)
}

// lines sends the lines that a process prints on a pipe to a channel.
func lines(r io.Reader) <-chan string {
	ch := make(chan string, 16)
	go func() {
		defer close(ch)
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			ch <- sc.Text()
		}
	}()
	return ch
}

func nextLine(t *testing.T, ch <-chan string) string {
	t.Helper()
	select {
	case l, ok := <-ch:
		if !ok {
			t.Fatal("the menu process ended without the line")
		}
		return l
	case <-time.After(10 * time.Second):
		t.Fatal("timeout waiting for the menu process")
	}
	return ""
}

// TestTerminalIsGivenBack starts the menu in a subprocess on a pseudo-terminal
// and ends it in each way. Afterwards the terminal settings must be the same,
// the test must report the way of ending, and the menu must not read the byte
// typed after it.
func TestTerminalIsGivenBack(t *testing.T) {
	for _, tc := range []struct {
		name string
		end  func(master *os.File, p *os.Process)
		want string
		next string // the byte left for the program; "Z" is typed after the menu if empty
	}{
		{"enter", func(m *os.File, _ *os.Process) { m.WriteString(down + enter) }, "chose 1", ""},
		{"enter and line", func(m *os.File, _ *os.Process) { m.WriteString(down + enter + "Q\n") }, "chose 1", "Q"},
		{"esc", func(m *os.File, _ *os.Process) { m.WriteString("\x1b") }, "cancelled", ""},
		{"ctrl-c", func(m *os.File, _ *os.Process) { m.WriteString("\x03") }, "cancelled", ""},
		{"eof", func(m *os.File, _ *os.Process) { m.Close() }, "cancelled", ""},
		{"TERM", func(_ *os.File, p *os.Process) { p.Signal(syscall.SIGTERM) }, "interrupted terminated", ""},
		{"HUP", func(_ *os.File, p *os.Process) { p.Signal(syscall.SIGHUP) }, "interrupted hangup", ""},
		{"INT", func(_ *os.File, p *os.Process) { p.Signal(syscall.SIGINT) }, "interrupted interrupt", ""},
		{"QUIT", func(_ *os.File, p *os.Process) { p.Signal(syscall.SIGQUIT) }, "interrupted quit", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			master, slave := openPty(t, 24, 80)
			before, err := term.GetState(int(slave.Fd()))
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(os.Args[0], "-test.run=^TestHelperChoose$")
			cmd.Env = append(os.Environ(), "MENU_HELPER=1")
			cmd.Stdin, cmd.Stderr = slave, slave
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
			results := lines(stdout)
			// The menu draws the footer after it subscribes to the signals and the
			// terminal is raw, so the test sends the ending to a ready menu.
			seen := make(chan struct{})
			go func() {
				defer close(seen)
				var got []byte
				buf := make([]byte, 256)
				for !strings.Contains(string(got), "changes the list") {
					n, err := master.Read(buf)
					if err != nil {
						return
					}
					got = append(got, buf[:n]...)
				}
				seen <- struct{}{}
			}()
			select {
			case <-seen:
			case <-time.After(10 * time.Second):
				t.Fatal("the menu was not drawn")
			}
			tc.end(master, cmd.Process)
			if got := nextLine(t, results); got != tc.want {
				t.Fatalf("menu ended with %q, want %q", got, tc.want)
			}
			if tc.name == "eof" {
				return // the terminal is gone: nothing to restore or type
			}
			after, _ := term.GetState(int(slave.Fd()))
			if !reflect.DeepEqual(before, after) {
				t.Error("terminal settings changed")
			}
			next := tc.next
			if next == "" {
				next = "Z"
				master.WriteString("Z\n")
			}
			if got := nextLine(t, results); got != fmt.Sprintf("next byte %q", next) {
				t.Errorf("the byte after the menu was %s, want %q", got, next)
			}
		})
	}
}

// TestInputAfterEnterStaysUnread writes the keys and a line in one write. The
// menu must take only the bytes up to Enter and leave the whole line unread.
func TestInputAfterEnterStaysUnread(t *testing.T) {
	for _, size := range []int{11, 101} {
		t.Run(fmt.Sprintf("%d bytes", size), func(t *testing.T) {
			line := strings.Repeat("x", size-1) + "\n"
			inR, inW, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer inR.Close()
			wakeR, wakeW, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer wakeR.Close()
			defer wakeW.Close()
			inW.WriteString(down + enter + line)
			inW.Close()
			i, err := run(inR, wakeR, io.Discard, items, 80)
			if i != 1 || err != nil {
				t.Fatalf("run = %d, %v; want 1, nil", i, err)
			}
			rest, err := io.ReadAll(inR)
			if err != nil {
				t.Fatal(err)
			}
			if string(rest) != line {
				t.Errorf("%d bytes left, want %d", len(rest), len(line))
			}
		})
	}
}

func TestParseKey(t *testing.T) {
	for _, tc := range []struct {
		name  string
		in    string
		key   key
		bytes int
	}{
		{"incomplete CSI", "\x1b[", keyNone, 0},
		{"CSI down", "\x1b[B", keyDown, 3},
		{"SS3 down", "\x1bOB", keyDown, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			k, n := parseKey([]byte(tc.in))
			if k != tc.key || n != tc.bytes {
				t.Fatalf("got %v, %d; want %v, %d", k, n, tc.key, tc.bytes)
			}
		})
	}
}

func TestNamesThatDoNotFitAreRefused(t *testing.T) {
	same := []Item{
		{Name: "deploy-catalog-service-europe-staging"},
		{Name: "deploy-catalog-service-europe-production"},
	}
	master, slave := openPty(t, 24, 32)
	before, err := term.GetState(int(slave.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	master.WriteString(enter) // lets a menu that is shown in error return
	i, err := Choose(slave, slave, same)
	if !errors.Is(err, ErrDoesNotFit) {
		t.Errorf("Choose = %d, %v; want ErrDoesNotFit", i, err)
	}
	after, _ := term.GetState(int(slave.Fd()))
	if !reflect.DeepEqual(before, after) {
		t.Error("terminal settings changed")
	}
}

func TestNameFitsAtTheBoundary(t *testing.T) {
	// "[x] " and 27 characters are 31 columns, which is width 32 minus one.
	for _, tc := range []struct {
		name string
		fits bool
	}{{strings.Repeat("a", 27), true}, {strings.Repeat("a", 28), false}} {
		master, slave := openPty(t, 24, 32)
		master.WriteString(enter)
		_, err := Choose(slave, slave, []Item{{Name: tc.name}})
		if got := errors.Is(err, ErrDoesNotFit); got == tc.fits {
			t.Errorf("%d characters: err = %v, fits = %v", len(tc.name), err, tc.fits)
		}
	}
}

func TestLongDescriptionIsCutAndFooterIsShort(t *testing.T) {
	// At width 40 the names fit, the footer does not and the description is cut.
	long := []Item{{Name: "a", Description: strings.Repeat("d", 100)}, {Name: "b"}}
	_, drawing, err := runKeys(t, long, 40, 0, sendEOF, enter)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(drawing, "[x] a  ddd") || strings.Contains(drawing, strings.Repeat("d", 40)) {
		t.Errorf("description not cut: %q", drawing)
	}
	if !strings.Contains(drawing, shortFooter+"\r\n") || strings.Contains(drawing, "masen --edit") {
		t.Errorf("short footer not used: %q", drawing)
	}
}

func TestNormalSelectionAt80Columns(t *testing.T) {
	i, drawing, err := runKeys(t, items, 80, 0, sendEOF, down+enter)
	if err != nil || i != 1 {
		t.Fatalf("Choose = %d, %v", i, err)
	}
	if !strings.Contains(drawing, footer+"\r\n") {
		t.Errorf("full footer missing: %q", drawing)
	}
}
