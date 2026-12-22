//go:build integration

package term

import (
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func pipePair(t *testing.T) *os.File {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close(); w.Close() })
	return r
}

// readAll reads from f until the deadline passes, and returns what it got.
func readAll(f *os.File, d time.Duration) string {
	var got []byte
	buf := make([]byte, 1024)
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		_ = f.SetReadDeadline(time.Now().Add(20 * time.Millisecond))
		n, _ := f.Read(buf)
		got = append(got, buf[:n]...)
	}
	return string(got)
}

func TestRelayTwoTerminalsGetOnlyTheirOwnStream(t *testing.T) {
	outM, outS := fakeHost(t)
	errM, errS := fakeHost(t)
	r, err := Start(pipePair(t), outS, errS)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	if r.Stdout() == r.Stderr() {
		t.Fatal("two host terminals need two pseudo-terminals")
	}
	if _, err := r.Stdout().WriteString("to-out\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Stderr().WriteString("to-err\n"); err != nil {
		t.Fatal(err)
	}
	readUntil(t, outM, "to-out")
	readUntil(t, errM, "to-err")
	// Late output of the other stream would show here.
	if got := readAll(outM, 150*time.Millisecond); strings.Contains(got, "to-err") {
		t.Errorf("stdout terminal got the stderr stream: %q", got)
	}
	if got := readAll(errM, 150*time.Millisecond); strings.Contains(got, "to-out") {
		t.Errorf("stderr terminal got the stdout stream: %q", got)
	}
}

func TestRelayTwoTerminalsHaveNoExtraCarriageReturn(t *testing.T) {
	outM, outS := fakeHost(t)
	errM, errS := fakeHost(t)
	r, err := Start(pipePair(t), outS, errS)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	_, _ = r.Stdout().WriteString("a\n")
	_, _ = r.Stderr().WriteString("b\n")
	// The host terminal converts the newline once.
	for _, c := range []struct {
		m    *os.File
		want string
	}{{outM, "a\r\n"}, {errM, "b\r\n"}} {
		readUntil(t, c.m, c.want)
	}
	if got := readAll(outM, 100*time.Millisecond) + readAll(errM, 100*time.Millisecond); strings.Contains(got, "\r\r") {
		t.Errorf("extra carriage return: %q", got)
	}
}

func TestRelaySharedTerminalKeepsOrder(t *testing.T) {
	hm, hs := fakeHost(t)
	r, err := Start(pipePair(t), hs, hs)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	if r.Stdout() != r.Stderr() {
		t.Fatal("one terminal needs one pseudo-terminal")
	}
	for _, s := range []string{"1", "2", "3", "4"} {
		f := r.Stdout()
		if s == "2" || s == "4" {
			f = r.Stderr()
		}
		if _, err := f.WriteString(s + "\n"); err != nil {
			t.Fatal(err)
		}
	}
	readUntil(t, hm, "1\r\n2\r\n3\r\n4\r\n")
}

func TestRelaySameTerminalByAnotherPathSharesPTY(t *testing.T) {
	_, hs := fakeHost(t)
	again, err := os.OpenFile(hs.Name(), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	r, err := Start(hs, again, again)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	if r.Stdin() != r.Stdout() || r.Stdout() != r.Stderr() {
		t.Fatal("two descriptors of one terminal must share one pseudo-terminal")
	}
}

func TestRelayStdinAndStdoutOnTwoTerminals(t *testing.T) {
	inM, inS := fakeHost(t)
	outM, outS := fakeHost(t)
	inBefore, outBefore := termios(t, inS), termios(t, outS)
	r, err := Start(inS, outS, outS)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	if r.Stdin() == r.Stdout() {
		t.Fatal("two host terminals need two pseudo-terminals")
	}
	if got := termios(t, inS); got.Lflag&(unix.ICANON|unix.ECHO) != 0 {
		t.Error("the stdin terminal must be in raw mode")
	}
	if got := termios(t, outS); got != outBefore {
		t.Error("the stdout terminal must keep its modes")
	}
	if !r.Suspendable() {
		t.Fatal("the relay must be suspendable")
	}
	// Input comes only from the stdin terminal.
	if _, err := inM.WriteString("typed\n"); err != nil {
		t.Fatal(err)
	}
	readUntil(t, r.Stdin(), "typed")
	// Output goes to the stdout terminal, not to the stdin terminal.
	if _, err := r.Stdout().WriteString("shown\n"); err != nil {
		t.Fatal(err)
	}
	readUntil(t, outM, "shown")
	if got := readAll(inM, 100*time.Millisecond); strings.Contains(got, "shown") {
		t.Errorf("the stdin terminal got the stdout stream: %q", got)
	}

	r.Suspend()
	if got := termios(t, inS); got != inBefore {
		t.Error("Suspend must restore the stdin terminal")
	}
	if err := r.Resume(); err != nil {
		t.Fatal(err)
	}
	if got := termios(t, inS); got.Lflag&(unix.ICANON|unix.ECHO) != 0 {
		t.Error("Resume must set raw mode")
	}
	r.Stop()
	if got := termios(t, inS); got != inBefore {
		t.Error("Stop must restore the stdin terminal")
	}
	if got := termios(t, outS); got != outBefore {
		t.Error("Stop must leave the stdout terminal as it was")
	}
}

func TestRelayWindowSizeOfEachTerminal(t *testing.T) {
	_, outS := fakeHost(t)
	_, errS := fakeHost(t)
	if err := unix.IoctlSetWinsize(int(outS.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: 10, Col: 20}); err != nil {
		t.Fatal(err)
	}
	if err := unix.IoctlSetWinsize(int(errS.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: 30, Col: 40}); err != nil {
		t.Fatal(err)
	}
	r, err := Start(pipePair(t), outS, errS)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	if ws := winsize(t, r.Stdout()); ws.Row != 10 || ws.Col != 20 {
		t.Errorf("stdout size %+v", ws)
	}
	if ws := winsize(t, r.Stderr()); ws.Row != 30 || ws.Col != 40 {
		t.Errorf("stderr size %+v", ws)
	}
}

// If the late output of the program reaches a stopped stdin terminal, which is
// in its normal mode, the host converts the newline too. The only effect is an
// extra carriage return.
func TestRelayOutputDuringSuspendIsDelivered(t *testing.T) {
	hm, hs := fakeHost(t)
	r, err := Start(hs, hs, hs)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	r.Suspend()
	if _, err := r.Stdout().WriteString("late\n"); err != nil {
		t.Fatal(err)
	}
	readUntil(t, hm, "late")
	if err := r.Resume(); err != nil {
		t.Fatal(err)
	}
}

func TestRelayStopWaitIsBoundedForAllTerminals(t *testing.T) {
	_, inS := fakeHost(t)
	_, outS := fakeHost(t)
	_, errS := fakeHost(t)
	r, err := Start(inS, outS, errS)
	if err != nil {
		t.Fatal(err)
	}
	// Another process keeps each slave open, so the output copiers see no end.
	for _, f := range []*os.File{r.Stdin(), r.Stdout(), r.Stderr()} {
		fd, err := unix.Dup(int(f.Fd()))
		if err != nil {
			t.Fatal(err)
		}
		defer unix.Close(fd)
	}
	start := time.Now()
	r.Stop()
	if d := time.Since(start); d > 2*settleTime+settleTime/2 {
		t.Errorf("Stop took %v for three terminals", d)
	}
}

func openFDs(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Skip(err)
	}
	return len(entries)
}

func TestRelayStartFailureClosesEverythingAndKeepsTerminal(t *testing.T) {
	_, inS := fakeHost(t)
	_, outS := fakeHost(t)
	_, errS := fakeHost(t)
	before := termios(t, inS)
	fds := openFDs(t)
	var old unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_NOFILE, &old); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unix.Setrlimit(unix.RLIMIT_NOFILE, &old) }()
	highest := 0
	entries, _ := os.ReadDir("/proc/self/fd")
	for _, e := range entries {
		var n int
		for _, c := range e.Name() {
			n = n*10 + int(c-'0')
		}
		if n > highest {
			highest = n
		}
	}
	failed := 0
	// A growing limit makes Start fail at each step that opens a descriptor.
	for limit := highest + 1; limit <= highest+12; limit++ {
		lim := unix.Rlimit{Cur: uint64(limit), Max: old.Max}
		if err := unix.Setrlimit(unix.RLIMIT_NOFILE, &lim); err != nil {
			t.Fatal(err)
		}
		r, err := Start(inS, outS, errS)
		_ = unix.Setrlimit(unix.RLIMIT_NOFILE, &old)
		if err == nil {
			r.Stop()
			continue
		}
		failed++
		if got := termios(t, inS); got != before {
			t.Fatalf("limit %d: the failed Start changed the stdin terminal", limit)
		}
		if got := openFDs(t); got != fds {
			t.Fatalf("limit %d: %d descriptors open, want %d", limit, got, fds)
		}
	}
	if failed == 0 {
		t.Fatal("no limit made Start fail")
	}
}

func TestPTYForRefusesDescriptorWithoutDeviceNumber(t *testing.T) {
	r := &Relay{}
	if _, err := r.ptyFor(pipePair(t), false); err == nil {
		t.Fatal("a descriptor without a device number must be an error")
	}
	if len(r.ptys) != 0 {
		t.Fatal("no pseudo-terminal must stay open")
	}
}
