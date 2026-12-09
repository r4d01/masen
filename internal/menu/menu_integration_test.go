//go:build integration

package menu

import (
	"bytes"
	"fmt"
	"os"
	"reflect"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// openPTY opens a pseudo-terminal pair.
func openPTY() (master, slave *os.File, err error) {
	mfd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	if err := unix.IoctlSetPointerInt(mfd, unix.TIOCSPTLCK, 0); err != nil {
		unix.Close(mfd)
		return nil, nil, err
	}
	n, err := unix.IoctlGetInt(mfd, unix.TIOCGPTN)
	if err != nil {
		unix.Close(mfd)
		return nil, nil, err
	}
	name := fmt.Sprintf("/dev/pts/%d", n)
	sfd, err := unix.Open(name, unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		unix.Close(mfd)
		return nil, nil, err
	}
	return os.NewFile(uintptr(mfd), "/dev/ptmx"), os.NewFile(uintptr(sfd), name), nil
}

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

var rows = []string{"Claude   Claude Code (unverified)", "Codex    Codex CLI (unverified)"}

func start(t *testing.T) *fixture {
	t.Helper()
	m, s, err := openPTY()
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
		r, err := Run(s, s, "masen: new profile /x", rows, false, f.signals)
		f.done <- runOut{r, err}
	}()
	f.expect("[ ] Codex")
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

func eqInts(a, b []int) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	return reflect.DeepEqual(a, b)
}

func TestRunSelect(t *testing.T) {
	tests := []struct {
		name  string
		keys  string
		want  []int
		final string
	}{
		{"down space enter", "\x1b[B \r", []int{1}, "masen: starting from Codex"},
		{"both", " \x1b[B \r", []int{0, 1}, "masen: starting from Claude, Codex"},
		{"enter alone", "\r", nil, "masen: starting from the empty template"},
		{"ss3 arrows and LF", "\x1bOB \x1bOA\n", []int{1}, "masen: starting from Codex"},
		{"unknown sequences ignored", "\x1b[1;5A\x1b[2~x \r", []int{0}, "masen: starting from Claude"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := start(t)
			// Keys typed ahead after Enter must be discarded.
			f.write(tc.keys + "abc")
			r := f.result()
			if r.err != nil || r.res.Cancelled || r.res.Signal != nil || !eqInts(r.res.Selected, tc.want) {
				t.Fatalf("got %+v, %v", r.res, r.err)
			}
			f.expect(tc.final)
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
	if r.err != nil || r.res.Cancelled || !eqInts(r.res.Selected, []int{0}) {
		t.Fatalf("got %+v, %v", r.res, r.err)
	}
	f.after()
}

func TestRunLoneEscCancels(t *testing.T) {
	f := start(t)
	f.write("\x1b")
	r := f.result()
	if r.err != nil || !r.res.Cancelled {
		t.Fatalf("got %+v, %v", r.res, r.err)
	}
	f.after()
}

func TestRunCancelKeys(t *testing.T) {
	for _, k := range []string{"\x03", "\x1c", "\x04"} {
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
	if _, err := Run(f, f, "t", rows, false, nil); err == nil {
		t.Fatal("want an error when input is not a terminal")
	}
}
