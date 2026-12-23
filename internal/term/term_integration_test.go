//go:build integration

package term

import (
	"bytes"
	"io"
	"os"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// fakeHost returns a pseudo-terminal pair that replaces the host terminal:
// masen gets the slave as stdin and stdout, and the test uses the master.
func fakeHost(t *testing.T) (master, slave *os.File) {
	t.Helper()
	m, s, err := OpenPTY()
	if err != nil {
		t.Skipf("no pseudo-terminal available: %v", err)
	}
	t.Cleanup(func() { m.Close(); s.Close() })
	return m, s
}

func termios(t *testing.T, f *os.File) unix.Termios {
	t.Helper()
	tio, err := unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS)
	if err != nil {
		t.Fatal(err)
	}
	return *tio
}

// readUntil reads from f until it saw want or the timeout passes.
func readUntil(t *testing.T, f *os.File, want string) {
	t.Helper()
	var got []byte
	buf := make([]byte, 1024)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		_ = f.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
		n, _ := f.Read(buf)
		got = append(got, buf[:n]...)
		if bytes.Contains(got, []byte(want)) {
			return
		}
	}
	t.Fatalf("did not see %q, got %q", want, got)
}

func winsize(t *testing.T, f *os.File) unix.Winsize {
	t.Helper()
	ws, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		t.Fatal(err)
	}
	return *ws
}

func TestRelayAllocatesSlaveAndKeepsPipes(t *testing.T) {
	hm, hs := fakeHost(t)
	_ = hm
	pr, pw, _ := os.Pipe()
	defer pr.Close()
	defer pw.Close()
	r, err := Start(hs, pw, hs)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	if r.Stdin() == hs || r.Stderr() == hs || !isTerminal(r.Stdin()) {
		t.Fatal("terminal descriptors must be replaced by the slave")
	}
	if r.Stdout() != pw {
		t.Fatal("pipe must pass through")
	}
	if r.Stdin() != r.Stderr() {
		t.Fatal("one slave for every terminal descriptor")
	}
}

func TestRelayRawModeAndRestore(t *testing.T) {
	hm, hs := fakeHost(t)
	_ = hm
	before := termios(t, hs)
	r, err := Start(hs, hs, hs)
	if err != nil {
		t.Fatal(err)
	}
	during := termios(t, hs)
	if during.Lflag&(unix.ICANON|unix.ECHO) != 0 {
		t.Fatalf("host terminal not in raw mode: lflag %#x", during.Lflag)
	}
	r.Stop()
	if after := termios(t, hs); after != before {
		t.Fatalf("termios not restored:\nbefore %+v\nafter  %+v", before, after)
	}
	r.Restore() // idempotent
}

func TestRelayRestoreWithoutStop(t *testing.T) {
	_, hs := fakeHost(t)
	before := termios(t, hs)
	r, err := Start(hs, hs, hs)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	r.Restore()
	r.Restore()
	if after := termios(t, hs); after != before {
		t.Fatal("termios not restored by Restore")
	}
}

func TestRelayWindowSize(t *testing.T) {
	hm, hs := fakeHost(t)
	want := unix.Winsize{Row: 30, Col: 100}
	if err := unix.IoctlSetWinsize(int(hm.Fd()), unix.TIOCSWINSZ, &want); err != nil {
		t.Fatal(err)
	}
	r, err := Start(hs, hs, hs)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	if got := winsize(t, r.Stdin()); got != want {
		t.Fatalf("initial size %+v, want %+v", got, want)
	}
	want = unix.Winsize{Row: 50, Col: 150}
	if err := unix.IoctlSetWinsize(int(hm.Fd()), unix.TIOCSWINSZ, &want); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(os.Getpid(), syscall.SIGWINCH); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for winsize(t, r.Stdin()) != want {
		if time.Now().After(deadline) {
			t.Fatalf("size after SIGWINCH %+v, want %+v", winsize(t, r.Stdin()), want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRelayCopiesBothWays(t *testing.T) {
	hm, hs := fakeHost(t)
	r, err := Start(hs, hs, hs)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	if _, err := hm.Write([]byte("typed\n")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 64)
	_ = r.Stdin().SetReadDeadline(time.Now().Add(3 * time.Second))
	n, err := r.Stdin().Read(buf)
	if err != nil || !bytes.Contains(buf[:n], []byte("typed")) {
		t.Fatalf("sandbox side read %q, %v", buf[:n], err)
	}
	if _, err := r.Stdout().Write([]byte("shown")); err != nil {
		t.Fatal(err)
	}
	readUntil(t, hm, "shown")
}

func TestRelayStopFlushesPendingInputAndKeepsOutput(t *testing.T) {
	hm, hs := fakeHost(t)
	r, err := Start(hs, hs, hs)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Stdout().Write([]byte("last words")); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { r.Stop(); close(done) }()
	time.Sleep(30 * time.Millisecond) // inside the 100 ms wait
	if _, err := hm.Write([]byte("late reply\n")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Stop did not return")
	}
	n, err := unix.IoctlGetInt(int(hs.Fd()), unix.TIOCINQ)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("%d bytes of host input left after Stop", n)
	}
	readUntil(t, hm, "last words")
}

func TestRelayStopDoesNotCloseHostStdin(t *testing.T) {
	_, hs := fakeHost(t)
	r, err := Start(hs, hs, hs)
	if err != nil {
		t.Fatal(err)
	}
	r.Stop()
	if !isTerminal(hs) {
		t.Fatal("host terminal closed by Stop")
	}
}

func TestRelayStopWithFullInputQueue(t *testing.T) {
	hm, hs := fakeHost(t)
	before := termios(t, hs)
	r, err := Start(hs, hs, hs)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()

	// Sandbox side in raw mode with no reader.
	slave := r.Stdin()
	tio := termios(t, slave)
	tio.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.PARMRK | unix.ISTRIP | unix.INLCR | unix.IGNCR | unix.ICRNL | unix.IXON
	tio.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.ISIG | unix.IEXTEN
	tio.Cc[unix.VMIN], tio.Cc[unix.VTIME] = 1, 0
	if err := unix.IoctlSetTermios(int(slave.Fd()), unix.TCSETS, &tio); err != nil {
		t.Fatal(err)
	}

	// Write host input until a writer blocks.
	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		chunk := bytes.Repeat([]byte("x"), 1024)
		for {
			if _, err := hm.Write(chunk); err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		_ = hm.SetWriteDeadline(time.Now())
		<-writerDone
	})

	inq := func() int {
		n, err := unix.IoctlGetInt(int(slave.Fd()), unix.TIOCINQ)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	deadline := time.Now().Add(5 * time.Second)
	last, same := -1, 0
	for same < 2 {
		if time.Now().After(deadline) {
			t.Fatal("input queue never stopped growing")
		}
		select {
		case <-writerDone:
			t.Fatal("writer returned before blocking")
		default:
		}
		time.Sleep(50 * time.Millisecond)
		if n := inq(); n > 0 && n == last {
			same++
		} else {
			same, last = 0, n
		}
	}

	done := make(chan struct{})
	go func() { r.Stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop hung with a full input queue")
	}
	if after := termios(t, hs); after != before {
		t.Fatalf("termios not restored:\nbefore %+v\nafter  %+v", before, after)
	}
	if _, err := unix.FcntlInt(hs.Fd(), unix.F_GETFD, 0); err != nil {
		t.Fatalf("host descriptor closed: %v", err)
	}
}

// A relay with a terminal output and a piped stdin must not change descriptor 0
// of the process when it stops.
func TestRelayStopKeepsDescriptorZeroWhenStdinIsNotTerminal(t *testing.T) {
	_, hs := fakeHost(t)
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer pr.Close()
	defer pw.Close()

	// Make sure that descriptor 0 is open, and restore it afterwards.
	saved, err := unix.Dup(0)
	if err == nil {
		defer func() { _ = unix.Dup2(saved, 0); _ = unix.Close(saved) }()
	}
	if err := unix.Dup2(int(pr.Fd()), 0); err != nil {
		t.Fatal(err)
	}
	before := fdIdentity(t, 0)

	r, err := Start(pr, hs, hs)
	if err != nil {
		t.Fatal(err)
	}
	r.Stop()

	if after := fdIdentity(t, 0); after != before {
		t.Fatalf("descriptor 0 changed: %v, was %v", after, before)
	}
}

type fileID struct{ dev, ino uint64 }

func fdIdentity(t *testing.T, fd int) fileID {
	t.Helper()
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		t.Fatalf("descriptor %d is not open: %v", fd, err)
	}
	return fileID{uint64(st.Dev), uint64(st.Ino)}
}

// An output-only relay does not own the input of the host terminal, so Stop
// leaves a queued line for the next reader.
func TestRelayOutputOnlyStopKeepsQueuedInput(t *testing.T) {
	hm, hs := fakeHost(t)
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	hostBefore := termios(t, hs)
	r, err := Start(null, hs, hs)
	if err != nil {
		t.Fatal(err)
	}
	if termios(t, hs) != hostBefore {
		t.Fatal("Start changed the settings of the host terminal")
	}
	// The host terminal converts the newline, so the relay must not.
	if _, err := r.Stdout().WriteString("LINE42\nEND"); err != nil {
		t.Fatal(err)
	}
	readExactly(t, hm, "LINE42\r\nEND")
	const line = "queued line\n"
	if _, err := hm.Write([]byte(line)); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		n, err := unix.IoctlGetInt(int(hs.Fd()), unix.TIOCINQ)
		if err != nil {
			t.Fatal(err)
		}
		if n == len(line) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d bytes queued before Stop, want %d", n, len(line))
		}
		time.Sleep(5 * time.Millisecond)
	}
	stopStart := time.Now()
	r.Stop()
	t.Logf("Stop took %v", time.Since(stopStart))
	if termios(t, hs) != hostBefore {
		t.Fatal("Stop changed the settings of the host terminal")
	}
	n, err := unix.IoctlGetInt(int(hs.Fd()), unix.TIOCINQ)
	if err != nil {
		t.Fatal(err)
	}
	if n != len(line) {
		t.Fatalf("%d bytes of host input left after Stop, want %d", n, len(line))
	}
}

// readExactly reads len(want) bytes from f within three seconds and compares
// them with want.
func readExactly(t *testing.T, f *os.File, want string) {
	t.Helper()
	if err := f.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(want))
	if _, err := io.ReadFull(f, got); err != nil {
		t.Fatalf("read %q: %v", got, err)
	}
	if string(got) != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRelaySuspendAndResume(t *testing.T) {
	hm, hs := fakeHost(t)
	before := termios(t, hs)
	r, err := Start(hs, hs, hs)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	if !r.Suspendable() {
		t.Fatal("a relay with raw mode must be suspendable")
	}

	r.Suspend()
	if r.Suspendable() {
		t.Error("a suspended relay must not be suspendable")
	}
	if got := termios(t, hs); got != before {
		t.Fatalf("termios not restored by Suspend:\nbefore %+v\nafter  %+v", before, got)
	}
	r.Suspend() // does nothing the second time

	// The shell can change the modes while masen is stopped.
	changed := before
	changed.Lflag &^= unix.ECHO
	if err := unix.IoctlSetTermios(int(hs.Fd()), unix.TCSETS, &changed); err != nil {
		t.Fatal(err)
	}
	if err := r.Resume(); err != nil {
		t.Fatal(err)
	}
	if got := termios(t, hs); got.Lflag&(unix.ICANON|unix.ECHO) != 0 {
		t.Fatalf("host terminal not in raw mode after Resume: lflag %#x", got.Lflag)
	}
	if _, err := hm.Write([]byte("typed\n")); err != nil {
		t.Fatal(err)
	}
	readUntil(t, r.Stdin(), "typed")

	r.Stop()
	if got := termios(t, hs); got != changed {
		t.Fatalf("Stop must restore the state that Resume saved:\nwant %+v\ngot  %+v", changed, got)
	}
}

func TestRelayInputDuringSuspendWaitsForResume(t *testing.T) {
	hm, hs := fakeHost(t)
	r, err := Start(hs, hs, hs)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	r.Suspend()
	if _, err := hm.Write([]byte("late\n")); err != nil {
		t.Fatal(err)
	}
	if err := r.Resume(); err != nil {
		t.Fatal(err)
	}
	// The relay does not copy input while it is suspended. The text stays in
	// the host terminal and reaches the program after Resume.
	readUntil(t, r.Stdin(), "late")
}

// hungUp waits until the pseudo-terminal slave reports a hangup. It polls and
// does not read, so a slave that is still open never blocks the test.
func hungUp(t *testing.T, slave *os.File) bool {
	t.Helper()
	fds := []unix.PollFd{{Fd: int32(slave.Fd())}}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := unix.Poll(fds, 50); err != nil && err != unix.EINTR {
			t.Fatal(err)
		}
		if fds[0].Revents&unix.POLLHUP != 0 {
			return true
		}
	}
	return false
}

// notHungUp checks that the slave keeps its terminal for a short time.
func notHungUp(slave *os.File) bool {
	fds := []unix.PollFd{{Fd: int32(slave.Fd())}}
	_, _ = unix.Poll(fds, 200)
	return fds[0].Revents&unix.POLLHUP == 0
}

func TestRelayClosedStdinTerminalHangsUpTheProgramTerminal(t *testing.T) {
	hm, hs := fakeHost(t)
	r, err := Start(hs, pipePair(t), pipePair(t))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	if !notHungUp(r.Stdin()) {
		t.Fatal("the program lost its terminal before the host terminal closed")
	}
	hm.Close()
	if !hungUp(t, r.Stdin()) {
		t.Fatal("the program terminal stayed open after the host terminal closed")
	}
	// The window size copy and Stop must cope with the closed master.
	_ = syscall.Kill(os.Getpid(), syscall.SIGWINCH)
	r.Stop()
}

func TestRelayClosedOutputTerminalHangsUpTheProgramTerminal(t *testing.T) {
	hm, hs := fakeHost(t)
	r, err := Start(pipePair(t), hs, hs)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	hm.Close()
	if _, err := r.Stdout().WriteString("x"); err != nil {
		t.Fatal(err)
	}
	if !hungUp(t, r.Stdout()) {
		t.Fatal("the program terminal stayed open after the host terminal closed")
	}
}

func TestRelayClosedStdoutTerminalKeepsTheInputTerminal(t *testing.T) {
	inM, inS := fakeHost(t)
	outM, outS := fakeHost(t)
	r, err := Start(inS, outS, outS)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	outM.Close()
	if _, err := r.Stdout().WriteString("x"); err != nil {
		t.Fatal(err)
	}
	if !hungUp(t, r.Stdout()) {
		t.Fatal("the stdout terminal of the program stayed open")
	}
	if !notHungUp(r.Stdin()) {
		t.Fatal("the stdin terminal of the program closed with the other terminal")
	}
	if _, err := inM.WriteString("typed\n"); err != nil {
		t.Fatal(err)
	}
	readUntil(t, r.Stdin(), "typed")
}

// The host stdin can be a read-only terminal. A write to it fails with EBADF
// although the terminal is open, and this must not close the terminal.
func TestRelayReadOnlyStdinTerminalStaysOpen(t *testing.T) {
	inM, inS := fakeHost(t)
	_, outS := fakeHost(t)
	ro, err := os.OpenFile(inS.Name(), os.O_RDONLY|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ro.Close() })
	r, err := Start(ro, outS, outS)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	if _, err := r.Stdin().WriteString("x"); err != nil { // output of the stdin terminal
		t.Fatal(err)
	}
	if !notHungUp(r.Stdin()) {
		t.Fatal("a write error of a read-only terminal closed the terminal")
	}
	if _, err := inM.WriteString("typed\n"); err != nil {
		t.Fatal(err)
	}
	readUntil(t, r.Stdin(), "typed")
}

func TestRelayInputClosedDuringSuspend(t *testing.T) {
	hm, hs := fakeHost(t)
	r, err := Start(hs, pipePair(t), pipePair(t))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	r.Suspend()
	if r.InputClosed() {
		t.Fatal("an open terminal is reported as closed")
	}
	hm.Close()
	if !r.InputClosed() {
		t.Fatal("a closed terminal is not reported")
	}
	if !hungUp(t, r.Stdin()) {
		t.Fatal("the program terminal stayed open")
	}
}

// readOnlyHost returns a read-only descriptor of a fake host terminal and the
// master of that terminal.
func readOnlyHost(t *testing.T) (master, ro *os.File) {
	t.Helper()
	m, s := fakeHost(t)
	ro, err := os.OpenFile(s.Name(), os.O_RDONLY|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ro.Close() })
	return m, ro
}

// writeInBackground writes size bytes to f and returns a channel that gets the
// result of the write.
func writeInBackground(f *os.File, size int) <-chan error {
	done := make(chan error, 1)
	go func() {
		_, err := f.Write(bytes.Repeat([]byte("z"), size))
		done <- err
	}()
	return done
}

func waitWrite(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the write of the program blocked")
	}
}

// With a read-only stdin terminal and two redirected outputs, the output of
// the program for its terminal reaches the host terminal, and a large write
// completes.
func TestRelayReadOnlyStdinOnlyShowsOutputAndPrompt(t *testing.T) {
	const size = 64 * 1024
	inM, ro := readOnlyHost(t)
	r, err := Start(ro, pipePair(t), pipePair(t))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	if _, err := r.Stdin().WriteString("PROMPTED\n"); err != nil {
		t.Fatal(err)
	}
	readUntil(t, inM, "PROMPTED")
	if _, err := inM.WriteString("answer\n"); err != nil {
		t.Fatal(err)
	}
	readUntil(t, r.Stdin(), "answer")

	got := make(chan int, 1)
	go func() {
		n := 0
		buf := make([]byte, 8192)
		for n < size {
			_ = inM.SetReadDeadline(time.Now().Add(3 * time.Second))
			m, err := inM.Read(buf)
			n += bytes.Count(buf[:m], []byte("z"))
			if err != nil {
				break
			}
		}
		got <- n
	}()
	waitWrite(t, writeInBackground(r.Stdin(), size))
	select {
	case n := <-got:
		if n != size {
			t.Fatalf("host terminal got %d bytes, want %d", n, size)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the output did not arrive in full")
	}
}

// If masen cannot open a writer, or the writer is another terminal, the run
// goes on, and masen drops the output.
func TestRelayReadOnlyStdinWithoutWriterDropsOutput(t *testing.T) {
	_, otherS := fakeHost(t)
	cases := map[string]func(*os.File) (*os.File, error){
		"open fails": func(*os.File) (*os.File, error) { return nil, os.ErrPermission },
		"other terminal": func(*os.File) (*os.File, error) {
			return os.OpenFile(otherS.Name(), os.O_WRONLY|syscall.O_NOCTTY, 0)
		},
	}
	for name, open := range cases {
		t.Run(name, func(t *testing.T) {
			old := openWriter
			openWriter = open
			t.Cleanup(func() { openWriter = old })
			inM, ro := readOnlyHost(t)
			out, errOut := pipePair(t), pipePair(t)
			before := openFDs(t)
			r, err := Start(ro, out, errOut)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Stop()
			waitWrite(t, writeInBackground(r.Stdin(), 64*1024))
			if _, err := inM.WriteString("answer\n"); err != nil {
				t.Fatal(err)
			}
			readUntil(t, r.Stdin(), "answer")
			if s := readAll(inM, 200*time.Millisecond); s != "" {
				t.Fatalf("the host terminal got dropped output: %.20q", s)
			}
			r.Stop()
			if after := openFDs(t); after > before {
				t.Fatalf("open descriptors: %d before, %d after", before, after)
			}
		})
	}
}

// If stdout is the same terminal, the relay opens no extra writer.
func TestRelayReadOnlyStdinWithTerminalOutputOpensNoWriter(t *testing.T) {
	opened := false
	old := openWriter
	openWriter = func(*os.File) (*os.File, error) { opened = true; return nil, os.ErrPermission }
	t.Cleanup(func() { openWriter = old })
	_, ro := readOnlyHost(t)
	rw, err := os.OpenFile(ro.Name(), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { rw.Close() })
	r, err := Start(ro, rw, rw)
	if err != nil {
		t.Fatal(err)
	}
	r.Stop()
	if opened {
		t.Fatal("the relay opened a writer although stdout is a terminal")
	}
}

// With a read-only stdin terminal, stdout and stderr keep their destinations.
func TestRelayReadOnlyStdinKeepsOutputDestinations(t *testing.T) {
	_, ro := readOnlyHost(t)
	out, errOut := pipePair(t), pipePair(t)
	r, err := Start(ro, out, errOut)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	if r.Stdout() != out || r.Stderr() != errOut {
		t.Fatal("stdout or stderr was replaced")
	}
	if r.Stdin() == ro || !isTerminal(r.Stdin()) {
		t.Fatal("stdin must be the pseudo-terminal")
	}
}

// A write error other than EIO ends the copier, but the program keeps its
// terminal. The host terminal is open for reading only, so the write fails
// with EBADF.
func TestRelayWriteErrorOtherThanEIOKeepsTerminal(t *testing.T) {
	_, ro := readOnlyHost(t)
	r, err := Start(pipePair(t), ro, ro)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	if _, err := r.Stdout().WriteString("x"); err != nil {
		t.Fatal(err)
	}
	for _, p := range r.ptys {
		select {
		case <-p.done: // the copier met the write error
		case <-time.After(5 * time.Second):
			t.Fatal("the copier did not end after the write error")
		}
	}
	if !notHungUp(r.Stdout()) {
		t.Fatal("a write error other than EIO closed the terminal of the program")
	}
}
