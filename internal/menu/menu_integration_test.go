//go:build integration

package menu

import (
	"bytes"
	"fmt"
	"os"
	"reflect"
	"slices"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/r4d01/masen/internal/term"
)

type runOut struct {
	res Result
	err error
}

type fixture struct {
	t            *testing.T
	m, s         *os.File
	before       unix.Termios
	signals      chan os.Signal
	done         chan runOut
	seen         []byte
	masterClosed bool
}

func start(t *testing.T) *fixture { return startMode(t, Checkbox) }

func startMode(t *testing.T, mode Mode) *fixture {
	t.Helper()
	m, s, err := term.OpenPTY()
	if err != nil {
		t.Skipf("no pseudo-terminal available: %v", err)
	}
	f := &fixture{t: t, m: m, s: s, signals: make(chan os.Signal, 1), done: make(chan runOut, 1)}
	t.Cleanup(func() {
		if !f.masterClosed {
			m.Close()
		}
		s.Close()
	})
	tio, err := unix.IoctlGetTermios(int(s.Fd()), unix.TCGETS)
	if err != nil {
		t.Fatal(err)
	}
	f.before = *tio
	go func() {
		r, err := Run(s, s, Options{Mode: mode, Title: testTitle, Rows: testRows, Signals: f.signals})
		f.done <- runOut{r, err}
	}()
	f.expect("Codex")
	return f
}

// expect reads from the master until want has been seen since the last
// expect, or fails after a deadline.
func (f *fixture) expect(want string) {
	f.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	buf := make([]byte, 4096)
	for {
		if i := bytes.Index(f.seen, []byte(want)); i >= 0 {
			f.seen = f.seen[i+len(want):]
			return
		}
		left := time.Until(deadline)
		if left <= 0 {
			f.t.Fatalf("did not see %q, got %q", want, f.seen)
		}
		fds := []unix.PollFd{{Fd: int32(f.m.Fd()), Events: unix.POLLIN}}
		if n, _ := unix.Poll(fds, int(left.Milliseconds())); n > 0 {
			if m, err := unix.Read(int(f.m.Fd()), buf); err == nil && m > 0 {
				f.seen = append(f.seen, buf[:m]...)
			}
		}
	}
}

// expectNoFinalLine reads what Run left on the terminal and fails if it
// contains a line of its own: the caller reports the choice.
func (f *fixture) expectNoFinalLine() {
	f.t.Helper()
	buf := make([]byte, 4096)
	for {
		fds := []unix.PollFd{{Fd: int32(f.m.Fd()), Events: unix.POLLIN}}
		if n, _ := unix.Poll(fds, 200); n == 0 {
			break
		}
		m, err := unix.Read(int(f.m.Fd()), buf)
		if err != nil || m == 0 {
			break
		}
		f.seen = append(f.seen, buf[:m]...)
	}
	if bytes.Contains(f.seen, []byte("starting from")) {
		f.t.Errorf("Run wrote a final line: %q", f.seen)
	}
}

func (f *fixture) write(s string) {
	f.t.Helper()
	if _, err := f.m.WriteString(s); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) result() runOut {
	f.t.Helper()
	select {
	case r := <-f.done:
		return r
	case <-time.After(5 * time.Second):
		f.t.Fatal("Run did not return")
		return runOut{}
	}
}

// after checks the terminal is as before and no reader of Run is left.
func (f *fixture) after() {
	f.t.Helper()
	tio, err := unix.IoctlGetTermios(int(f.s.Fd()), unix.TCGETS)
	if err != nil {
		f.t.Fatal(err)
	}
	if !reflect.DeepEqual(*tio, f.before) {
		f.t.Errorf("termios changed:\n got %+v\nwant %+v", *tio, f.before)
	}
	if n, err := unix.IoctlGetInt(int(f.s.Fd()), unix.TIOCINQ); err != nil || n != 0 {
		f.t.Errorf("TIOCINQ = %d, %v; want 0", n, err)
	}
	if f.masterClosed {
		return
	}
	// One more line written to the master must be readable by the test.
	f.write("x\n")
	fds := []unix.PollFd{{Fd: int32(f.s.Fd()), Events: unix.POLLIN}}
	if n, _ := unix.Poll(fds, 3000); n != 1 {
		f.t.Fatal("byte written after Run not readable")
	}
	b := make([]byte, 8)
	n, err := unix.Read(int(f.s.Fd()), b)
	if err != nil || string(b[:n]) != "x\n" {
		f.t.Errorf("read %q, %v; want %q (a goroutine of Run stole it?)", b[:n], err, "x\n")
	}
}

func TestRunSelect(t *testing.T) {
	tests := []struct {
		name string
		keys string
		want []int
	}{
		{"down space enter", "\x1b[B \r", []int{1}},
		{"both", " \x1b[B \r", []int{0, 1}},
		{"enter alone", "\r", nil},
		{"ss3 arrows and LF", "\x1bOB \x1bOA\n", []int{1}},
		{"unknown sequences ignored", "\x1b[1;5A\x1b[2~x \r", []int{0}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := start(t)
			// Keys typed ahead after Enter must be discarded.
			f.write(tc.keys + "abc")
			r := f.result()
			if r.err != nil || r.res.Cancelled || r.res.Signal != nil || !slices.Equal(r.res.Selected, tc.want) {
				t.Fatalf("got %+v, %v", r.res, r.err)
			}
			f.expectNoFinalLine()
			f.after()
		})
	}
}

func TestRunSplitEscape(t *testing.T) {
	f := start(t)
	f.write("\x1b[B")
	f.write("\x1b")
	time.Sleep(20 * time.Millisecond)
	f.write("[A")
	f.write(" \r")
	r := f.result()
	if r.err != nil || r.res.Cancelled || !slices.Equal(r.res.Selected, []int{0}) {
		t.Fatalf("got %+v, %v", r.res, r.err)
	}
	f.after()
}

func TestRunCancelKeys(t *testing.T) {
	for _, k := range []string{"\x1b", "\x03", "\x1c", "\x04"} {
		t.Run(fmt.Sprintf("%#x", k), func(t *testing.T) {
			f := start(t)
			f.write(" " + k)
			r := f.result()
			if r.err != nil || !r.res.Cancelled || len(r.res.Selected) != 0 {
				t.Fatalf("got %+v, %v", r.res, r.err)
			}
			f.after()
		})
	}
}

func TestRunHangup(t *testing.T) {
	f := start(t)
	f.m.Close()
	f.masterClosed = true
	r := f.result()
	if r.err != nil || !r.res.Cancelled {
		t.Fatalf("got %+v, %v", r.res, r.err)
	}
	if tio, err := unix.IoctlGetTermios(int(f.s.Fd()), unix.TCGETS); err == nil && !reflect.DeepEqual(*tio, f.before) {
		t.Errorf("termios not restored after hang-up")
	}
}

func TestRunSignal(t *testing.T) {
	f := start(t)
	f.signals <- syscall.SIGTERM
	r := f.result()
	if r.err != nil || r.res.Cancelled || r.res.Signal != syscall.SIGTERM {
		t.Fatalf("got %+v, %v", r.res, r.err)
	}
	f.after()
}

func TestRunRawModeFailure(t *testing.T) {
	f, err := os.Open("/dev/null")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := Run(f, f, Options{Mode: Checkbox, Title: "t", Rows: testRows}); err == nil {
		t.Fatal("want an error when input is not a terminal")
	}
}

func TestRunSingle(t *testing.T) {
	f := startMode(t, Single)
	if bytes.Contains(f.seen, []byte("[ ]")) {
		t.Fatalf("boxes in Single mode: %q", f.seen)
	}
	f.write("\x1b[B \rabc")
	r := f.result()
	if r.err != nil || r.res.Cancelled || r.res.Signal != nil || !slices.Equal(r.res.Selected, []int{1}) {
		t.Fatalf("got %+v, %v", r.res, r.err)
	}
	f.expectNoFinalLine()
	f.after()
}

func TestRunSingleEnterFirst(t *testing.T) {
	f := startMode(t, Single)
	f.write("\r")
	r := f.result()
	if r.err != nil || !slices.Equal(r.res.Selected, []int{0}) {
		t.Fatalf("got %+v, %v", r.res, r.err)
	}
	f.after()
}

func TestRunSingleCancel(t *testing.T) {
	for _, k := range []string{"\x1b", "\x03", "\x1c", "\x04"} {
		t.Run(fmt.Sprintf("%#x", k), func(t *testing.T) {
			f := startMode(t, Single)
			f.write("\x1b[B" + k)
			r := f.result()
			if r.err != nil || !r.res.Cancelled || len(r.res.Selected) != 0 {
				t.Fatalf("got %+v, %v", r.res, r.err)
			}
			f.after()
		})
	}
}

func TestRunSingleSignal(t *testing.T) {
	f := startMode(t, Single)
	f.signals <- syscall.SIGTERM
	r := f.result()
	if r.err != nil || r.res.Signal != syscall.SIGTERM {
		t.Fatalf("got %+v, %v", r.res, r.err)
	}
	f.after()
}
