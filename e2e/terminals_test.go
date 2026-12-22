//go:build e2e

package e2e

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// collector is a host terminal that the test reads. The slave is the file to
// give to masen.
type collector struct {
	slave *os.File
	out   *procBuf
}

func newCollector(t *testing.T) *collector {
	t.Helper()
	master, slave := openPTY(t)
	c := &collector{slave: slave, out: &procBuf{}}
	go io.Copy(c.out, master) // ends with EIO or when the test closes the master
	t.Cleanup(func() { master.Close(); slave.Close() })
	return c
}

// waitFor waits until the terminal output has text.
func (c *collector) waitFor(t *testing.T, text string) {
	t.Helper()
	deadline := time.Now().Add(waitLimit)
	for !strings.Contains(c.out.String(), text) {
		if time.Now().After(deadline) {
			t.Fatalf("timeout while waiting for %q\nterminal output:\n%q", text, c.out.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// sameFile is a shell command that prints SAME if the descriptors a and b
// name the same terminal, and DIFFERENT if not.
func sameFile(a, b int) string {
	return fmt.Sprintf(`if [ "$(readlink /proc/$$/fd/%d)" = "$(readlink /proc/$$/fd/%d)" ]; then echo SAME; else echo DIFFERENT; fi`, a, b)
}

func TestStdoutAndStderrOnTwoTerminals(t *testing.T) {
	e := newEnv(t)
	outT, errT := newCollector(t), newCollector(t)
	script := `echo out-line; echo err-line >&2; echo end-out; echo end-err >&2; ` +
		"x=$(" + sameFile(1, 2) + `); echo $x >&2; echo end-check >&2`
	r := runOptsIn(t, e, runOpts{Stdout: outT.slave, Stderr: errT.slave}, "sh", "-c", script)
	if r.Code != 0 {
		t.Fatalf("exit code %d", r.Code)
	}
	outT.waitFor(t, "end-out\r\n")
	errT.waitFor(t, "end-check\r\n")
	if got := outT.out.String(); got != "out-line\r\nend-out\r\n" {
		t.Errorf("stdout terminal got %q", got)
	}
	// The warning and the summary of masen come first on stderr.
	if got := errT.out.String(); !strings.HasSuffix(got, "\r\nerr-line\r\nend-err\r\nDIFFERENT\r\nend-check\r\n") || strings.Contains(got, "out-line") {
		t.Errorf("stderr terminal got %q", got)
	}
}

func TestStdoutAndStderrOnOneTerminalKeepOrder(t *testing.T) {
	e := newEnv(t)
	c := newCollector(t)
	script := `for i in 1 2 3 4 5 6; do if [ $((i % 2)) = 0 ]; then echo line$i >&2; else echo line$i; fi; done; ` +
		sameFile(1, 2)
	runOptsIn(t, e, runOpts{Stdout: c.slave, Stderr: c.slave}, "sh", "-c", script)
	c.waitFor(t, "SAME\r\n")
	want := "line1\r\nline2\r\nline3\r\nline4\r\nline5\r\nline6\r\nSAME\r\n"
	if got := c.out.String(); !strings.HasSuffix(got, "\r\n"+want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDevTTYAndPTSShareOnePseudoTerminal(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	// Stdin and stderr are /dev/pts/N. The shell opens /dev/tty for stdout.
	script := "echo A; echo B >&2; " + sameFile(0, 1) + "; " + sameFile(1, 2) + "; echo END"
	s.send(masenBin + " sh -c '" + script + "' > /dev/tty\n")
	s.waitCount("END\r\n", 1)
	s.until("the output in order", func() bool {
		return strings.Contains(s.out.String(), "A\r\nB\r\nSAME\r\nSAME\r\nEND\r\n")
	})
	s.nextPrompt()
}

// A program on a stdin terminal and a stdout on another terminal: text for
// /dev/tty goes to the stdin terminal, and job control works.
func TestStdinAndStdoutOnTwoTerminals(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	before := s.ttyModes("BEFORE")
	outT := newCollector(t)
	outPath := outT.slave.Name()

	s.send(masenBin + ` sh -c 'echo TO-TTY > /dev/tty; echo TO-STDOUT; ` + sameFile(0, 1) +
		`; while read l; do echo "got-$l"; done' > ` + outPath + "\n")
	s.masenPID()
	s.waitCount("TO-TTY\r\n", 1)
	outT.waitFor(t, "DIFFERENT\r\n")
	if strings.Contains(s.out.String(), "TO-STDOUT\r\n") {
		t.Errorf("the stdin terminal got the stdout stream:\n%q", s.out.String())
	}
	if strings.Contains(outT.out.String(), "TO-TTY") {
		t.Errorf("the stdout terminal got the /dev/tty text:\n%q", outT.out.String())
	}
	converse(t, s.master, outT.out, "first")
	for round := 1; round <= 2; round++ {
		s.send(ctrlZ)
		s.nextPrompt()
		s.waitStopped("sh", true)
		if got := s.ttyModes("STOPPED"); got != before {
			t.Errorf("terminal modes after Ctrl-Z: %q, want %q", got, before)
		}
		s.send("fg\n")
		converse(t, s.master, outT.out, "again"+string(rune('0'+round)))
	}
	s.send(ctrlC)
	s.nextPrompt()
	if got := s.ttyModes("AFTER"); got != before {
		t.Errorf("terminal modes after Ctrl-C: %q, want %q", got, before)
	}
}

// A paused terminal blocks the output of masen. The test pauses it in two
// ways: TCOOFF stops the output of the terminal, and a full terminal that
// nobody reads accepts no more bytes.
type pauseKind struct {
	name  string
	pause func(t *testing.T, slave *os.File)
}

var pauseKinds = []pauseKind{
	{"TCOOFF", func(t *testing.T, slave *os.File) {
		t.Helper()
		if err := unix.IoctlSetInt(int(slave.Fd()), unix.TCXONC, unix.TCOOFF); err != nil {
			t.Fatal(err)
		}
	}},
	{"unread", fillTerminal},
}

// fillTerminal writes to the terminal until its buffers are full. Nobody reads
// the master side, so every later write blocks. The test opens the slave again
// for this, to get the non-blocking mode for this descriptor only.
func fillTerminal(t *testing.T, slave *os.File) {
	t.Helper()
	fd, err := unix.Open(slave.Name(), unix.O_WRONLY|unix.O_NONBLOCK|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	fillUntilFull(t, fd)
}

// fillUntilFull writes to the non-blocking descriptor until it is full. The
// kernel moves buffered bytes on its own after a failed write, so the function
// repeats the write until a pause does not make room.
func fillUntilFull(t *testing.T, fd int) {
	t.Helper()
	chunk := bytes.Repeat([]byte("f"), 4096)
	for {
		for {
			_, err := unix.Write(fd, chunk)
			if errors.Is(err, unix.EAGAIN) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		time.Sleep(100 * time.Millisecond)
		if _, err := unix.Write(fd, chunk); errors.Is(err, unix.EAGAIN) {
			return
		} else if err != nil {
			t.Fatal(err)
		}
	}
}

// terminalRun is masen on three terminals. The program signals with a file
// that it is ready, so that the test can pause a terminal while the run is
// going, and then waits for a line on stdin.
type terminalRun struct {
	t               *testing.T
	e               *testEnv
	in, out, errT   *os.File // masters
	inS, outS, errS *os.File // slaves
	modes           *unix.Termios
	cmd             *exec.Cmd
	done            chan error
}

// startTerminalRun starts masen with the script. The test reads the master of a
// terminal only if its flag is set. With oneTerminal, stdin, stdout and stderr
// are the same terminal, and the test reads nothing.
func startTerminalRun(t *testing.T, e *testEnv, oneTerminal, readOut, readErr bool, script string) *terminalRun {
	t.Helper()
	r := &terminalRun{t: t, e: e, done: make(chan error, 1)}
	r.in, r.inS = openPTY(t)
	if oneTerminal {
		r.out, r.outS, r.errT, r.errS = r.in, r.inS, r.in, r.inS
		readOut, readErr = false, false
	} else {
		r.out, r.outS = openPTY(t)
		r.errT, r.errS = openPTY(t)
	}
	t.Cleanup(func() {
		for _, f := range []*os.File{r.in, r.out, r.errT, r.inS, r.outS, r.errS} {
			f.Close()
		}
	})
	if readOut {
		go io.Copy(io.Discard, r.out)
	}
	if readErr {
		go io.Copy(io.Discard, r.errT)
	}
	modes, err := unix.IoctlGetTermios(int(r.inS.Fd()), unix.TCGETS)
	if err != nil {
		t.Fatal(err)
	}
	r.modes = modes
	r.cmd = masenOnTerminalCmd(e, "sh", "-c", script)
	r.cmd.Stdin, r.cmd.Stdout, r.cmd.Stderr = r.inS, r.outS, r.errS
	r.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := r.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Kill(-r.cmd.Process.Pid, syscall.SIGKILL) })
	go func() { r.done <- r.cmd.Wait() }()
	return r
}

// waitReady waits until the program created the file "ready".
func (r *terminalRun) waitReady() {
	r.t.Helper()
	waitForFile(r.t, filepath.Join(r.e.WorkDir, "ready"))
}

// waitForFile waits until the file exists.
func waitForFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(waitLimit)
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the file %s did not appear", path)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// finish tells the program to go on. It checks that masen ends within the limit
// with the exit code of the program, and that the terminal on stdin has its
// old modes. It returns the time that masen needed.
func (r *terminalRun) finish(wantCode int) time.Duration {
	r.t.Helper()
	start := time.Now()
	if _, err := r.in.WriteString("go\n"); err != nil {
		r.t.Fatal(err)
	}
	var err error
	select {
	case err = <-r.done:
	case <-time.After(pausedStopLimit):
		r.t.Fatalf("masen did not end within %v", pausedStopLimit)
	}
	elapsed := time.Since(start)
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		r.t.Fatal(err)
	}
	if code != wantCode {
		r.t.Errorf("exit code %d, want %d", code, wantCode)
	}
	now, err := unix.IoctlGetTermios(int(r.inS.Fd()), unix.TCGETS)
	if err != nil {
		r.t.Fatal(err)
	}
	if *now != *r.modes {
		r.t.Errorf("the terminal on stdin has other modes after the run:\n got %+v\nwant %+v", *now, *r.modes)
	}
	return elapsed
}

// pausedStopLimit is much more than the limits of masen (1.5 seconds and 0.5
// seconds) and much less than the time of a run that never ends.
const pausedStopLimit = 8 * time.Second

const (
	// moreOutput is so short that the program writes it without a wait and
	// ends while the host terminal still holds the output back.
	moreOutput  = `head -c 6000 /dev/zero | tr '\0' x; `
	refusedCurl = netNoNoProxy + `curl -sS -m 10 http://127.0.0.1:1/ >/dev/null 2>&1; `
	readyAndGo  = `touch ready; read go; `
)

func TestStopWithPausedTerminal(t *testing.T) {
	netNeed(t, "curl")
	for _, k := range pauseKinds {
		for _, c := range []struct {
			name               string
			one                bool // stdin, stdout and stderr are one terminal
			pauseOut, pauseErr bool
			script             string
		}{
			{"remaining output", false, true, false, moreOutput},
			{"refusals list", false, false, true, refusedCurl},
			{"output and refusals list", false, true, true, refusedCurl + moreOutput},
			{"one terminal/remaining output", true, true, false, moreOutput},
			{"one terminal/output and refusals list", true, true, true, refusedCurl + moreOutput},
		} {
			t.Run(k.name+"/"+c.name, func(t *testing.T) {
				e := newEnv(t)
				netProject(t, e, "allowed.invalid")
				// The test reads the master of every terminal that it does not pause.
				r := startTerminalRun(t, e, c.one, !c.pauseOut, !c.pauseErr, readyAndGo+c.script+"exit 3")
				r.waitReady()
				if c.pauseOut {
					k.pause(t, r.outS)
				}
				if c.pauseErr && !c.one {
					k.pause(t, r.errS)
				}
				d := r.finish(3)
				t.Logf("masen ended %v after the input", d.Round(10*time.Millisecond))
			})
		}
	}
}

// A terminal that reads slowly still gets all output that fits in the time
// limit.
func TestStopWithSlowTerminal(t *testing.T) {
	e := newEnv(t)
	r := startTerminalRun(t, e, false, false, true, readyAndGo+"head -c 40000 /dev/zero | tr '\\0' x; exit 4")
	r.waitReady()
	got := make(chan int, 1)
	go func() {
		n := 0
		buf := make([]byte, 2000)
		for {
			m, err := r.out.Read(buf)
			n += bytes.Count(buf[:m], []byte("x"))
			if err != nil {
				got <- n
				return
			}
			time.Sleep(40 * time.Millisecond)
		}
	}()
	r.finish(4)
	r.outS.Close() // the last slave side: masen and the program closed theirs
	select {
	case n := <-got:
		if n != 40000 {
			t.Errorf("the slow terminal got %d of 40000 bytes", n)
		}
	case <-time.After(waitLimit):
		t.Fatal("the slow terminal did not reach the end of the output")
	}
}

// With a pipe on stderr, masen waits for the reader as before, so the
// refusals list is not lost.
func TestFullStderrPipeGetsRefusals(t *testing.T) {
	netNeed(t, "curl")
	e := newEnv(t)
	netProject(t, e, "allowed.invalid")
	rd, wr, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { rd.Close(); wr.Close() })
	goR, goW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { goR.Close(); goW.Close() })
	cmd := masenOnTerminalCmd(e, "sh", "-c", readyAndGo+refusedCurl+"exit 5")
	cmd.Stdin, cmd.Stderr = goR, wr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); cmd.Process.Kill() })
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	// Fill the pipe while the program runs, so that the messages before the run
	// get through. Another open file description gives the non-blocking mode
	// without a change for masen.
	waitForFile(t, filepath.Join(e.WorkDir, "ready"))
	fd, err := unix.Open(fmt.Sprintf("/proc/self/fd/%d", wr.Fd()), unix.O_WRONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	fillUntilFull(t, fd)
	unix.Close(fd)
	if _, err := goW.WriteString("go\n"); err != nil {
		t.Fatal(err)
	}
	// Both time limits of the terminal case have passed, and masen still waits.
	select {
	case err := <-done:
		t.Fatalf("masen ended with a full pipe on stderr: %v", err)
	case <-time.After(3 * time.Second):
	}
	wr.Close()
	var text bytes.Buffer
	io.Copy(&text, rd)
	select {
	case err := <-done:
		if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 5 {
			t.Errorf("masen ended with %v, want exit code 5", err)
		}
	case <-time.After(waitLimit):
		t.Fatal("masen did not end after the reader emptied the pipe")
	}
	if !strings.Contains(text.String(), "Refused requests:") || !strings.Contains(text.String(), "127.0.0.1:1") {
		t.Errorf("no refusals list in the stderr pipe: %q", text.String())
	}
}

// closedTerminalLimit is much more than the 125 ms that a run needs after the
// terminal closed, and much less than the time of a run that never ends.
const closedTerminalLimit = 8 * time.Second

// waitEnd waits for the end of a run that started with startOnTerminal or a
// similar helper.
func waitEnd(t *testing.T, done <-chan error, what string) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(closedTerminalLimit):
		t.Fatalf("masen did not end within %v after %s", closedTerminalLimit, what)
	}
}

// startReady starts masen on a terminal and returns when the program is ready.
// The program creates the file "ready" and then runs the rest of the script.
// The terminal must not close earlier, because masen then sees no terminal.
func startReady(t *testing.T, e *testEnv, cmd *exec.Cmd) (master *os.File, done chan error) {
	t.Helper()
	master, _, done = startOnTerminal(t, cmd)
	waitForFile(t, filepath.Join(e.WorkDir, "ready"))
	return master, done
}

// The program waits for input. If the terminal closes, the program must not
// wait for ever, although masen has no controlling terminal.
func TestClosedTerminalWithoutControllingTerminal(t *testing.T) {
	e := newEnv(t)
	cmd := masenOnTerminalCmd(e, "sh", "-c", `touch ready; read l; echo ended >ended`)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	master, done := startReady(t, e, cmd)
	master.Close()
	waitEnd(t, done, "the terminal closed")
}

// A program that ignores SIGHUP loses its terminal, so its read fails.
func TestClosedTerminalProgramIgnoresSIGHUP(t *testing.T) {
	e := newEnv(t)
	cmd := masenOnTerminalCmd(e, "sh", "-c", `trap '' HUP; touch ready; while read l; do :; done; echo ended >ended`)
	master, done := startReady(t, e, cmd)
	master.Close()
	waitEnd(t, done, "the terminal closed")
	if _, err := os.Stat(filepath.Join(e.WorkDir, "ended")); err != nil {
		t.Errorf("the program did not end its loop: %v", err)
	}
}

// Stdin is a pipe and only the stdout terminal closes. The program writes
// without end, so it ends only if a write fails.
func TestClosedStdoutTerminalWithPipedStdin(t *testing.T) {
	e := newEnv(t)
	cmd := masenOnTerminalCmd(e, "sh", "-c", `touch ready; while echo xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx; do :; done; echo ended >ended`)
	cmd.Stdin = openIdlePipe(t)
	// The terminal is not the controlling terminal, so no SIGHUP reaches masen.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	master, done := startReady(t, e, cmd)
	master.Close()
	waitEnd(t, done, "the terminal closed")
}

// Stdout and stderr are files and only the stdin terminal closes.
func TestClosedStdinTerminalWithOutputFiles(t *testing.T) {
	e := newEnv(t)
	master, slave := openPTY(t)
	t.Cleanup(func() { master.Close(); slave.Close() })
	log, err := os.Create(filepath.Join(t.TempDir(), "log"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Close() })
	cmd := masenOnTerminalCmd(e, "sh", "-c", `touch ready; read l`)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // no SIGHUP reaches masen
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
	slave.Close()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	waitForFile(t, filepath.Join(e.WorkDir, "ready"))
	master.Close()
	waitEnd(t, done, "the terminal closed")
}

// Only the stdout terminal closes. The program gets a write error and reads
// its input from the stdin terminal.
func TestClosedStdoutTerminalKeepsInput(t *testing.T) {
	e := newEnv(t)
	r := startTerminalRun(t, e, false, true, true,
		`touch ready; while echo xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx; do :; done; read go; echo "$go" >answer`)
	r.waitReady()
	r.out.Close()
	r.finish(0) // sends "go" on the stdin terminal
	got, err := os.ReadFile(filepath.Join(e.WorkDir, "answer"))
	if err != nil || strings.TrimSpace(string(got)) != "go" {
		t.Errorf("answer %q, %v; want the line from the stdin terminal", got, err)
	}
}
