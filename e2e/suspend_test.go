//go:build e2e

package e2e

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	ctrlC = "\x03"
	ctrlD = "\x04"
	ctrlZ = "\x1a"

	shellPrompt = "PROMPT_OK> "
	waitLimit   = 20 * time.Second
)

// jobShell is an interactive Bash on a pseudo-terminal. The test types into it.
type jobShell struct {
	t       *testing.T
	master  *os.File
	out     *procBuf
	done    chan error
	pid     int
	prompts int // the number of prompts that the test already used
}

func startJobShell(t *testing.T, e *testEnv) *jobShell {
	t.Helper()
	cmd := exec.Command("bash", "--norc", "--noprofile", "--noediting", "-i")
	cmd.Dir = e.WorkDir
	cmd.Env = []string{"HOME=" + e.Home, "PATH=" + os.Getenv("PATH"), "NO_COLOR=1", "PS1=" + shellPrompt, "TERM=dumb"}
	master, out, done := startOnTerminal(t, cmd)
	s := &jobShell{t: t, master: master, out: out, done: done, pid: cmd.Process.Pid}
	s.nextPrompt()
	return s
}

func (s *jobShell) send(text string) {
	s.t.Helper()
	if _, err := s.master.WriteString(text); err != nil {
		s.t.Fatalf("writing to the terminal: %v", err)
	}
}

// until waits for cond with a deadline.
func (s *jobShell) until(what string, cond func() bool) {
	s.t.Helper()
	deadline := time.Now().Add(waitLimit)
	for !cond() {
		if time.Now().After(deadline) {
			s.t.Fatalf("timeout while waiting for %s\nterminal output:\n%q", what, s.out.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// nextPrompt waits for one more prompt than before.
func (s *jobShell) nextPrompt() {
	s.t.Helper()
	s.prompts++
	s.until("the shell prompt", func() bool { return strings.Count(s.out.String(), shellPrompt) >= s.prompts })
}

// waitCount waits until the output has at least n copies of text.
func (s *jobShell) waitCount(text string, n int) {
	s.t.Helper()
	s.until(fmt.Sprintf("%d x %q", n, text), func() bool { return strings.Count(s.out.String(), text) >= n })
}

// ttyModes returns the terminal modes of the shell, as stty -g prints them.
func (s *jobShell) ttyModes(tag string) string {
	s.t.Helper()
	s.send("echo " + tag + "=$(stty -g)\n")
	s.nextPrompt()
	for _, line := range strings.Split(s.out.String(), "\n") {
		if strings.HasPrefix(line, tag+"=") {
			return strings.TrimSpace(line)[len(tag)+1:]
		}
	}
	s.t.Fatalf("no modes for %s in %q", tag, s.out.String())
	return ""
}

// procInfo is the state of one process.
type procInfo struct {
	pid, ppid int
	comm      string
	state     byte
}

func readProcs(t *testing.T) []procInfo {
	t.Helper()
	dirs, err := filepath.Glob("/proc/[0-9]*/stat")
	if err != nil {
		t.Fatal(err)
	}
	var out []procInfo
	for _, f := range dirs {
		b, err := os.ReadFile(f)
		if err != nil {
			continue // the process ended
		}
		text := string(b)
		open, closeP := strings.IndexByte(text, '('), strings.LastIndexByte(text, ')')
		if open < 0 || closeP < open || len(text) < closeP+5 {
			continue
		}
		pid, _ := strconv.Atoi(text[:open-1])
		fields := strings.Fields(text[closeP+2:])
		if len(fields) < 2 {
			continue
		}
		ppid, _ := strconv.Atoi(fields[1])
		out = append(out, procInfo{pid: pid, ppid: ppid, comm: text[open+1 : closeP], state: fields[0][0]})
	}
	return out
}

// below returns the processes that descend from root.
func below(procs []procInfo, root int) []procInfo {
	in := map[int]bool{root: true}
	var out []procInfo
	for changed := true; changed; {
		changed = false
		for _, p := range procs {
			if !in[p.pid] && in[p.ppid] {
				in[p.pid] = true
				out = append(out, p)
				changed = true
			}
		}
	}
	return out
}

// masenPID waits for the masen process that the shell started.
func (s *jobShell) masenPID() int {
	s.t.Helper()
	pid := 0
	s.until("the masen process", func() bool {
		for _, p := range readProcs(s.t) {
			if p.ppid == s.pid && p.comm == "masen" {
				pid = p.pid
				return true
			}
		}
		return false
	})
	return pid
}

// waitStopped waits until every process that has one of the names, and descends
// from the shell, is stopped (stopped true) or none of them is stopped. At
// least one such process must exist.
func (s *jobShell) waitStopped(names string, stopped bool) {
	s.t.Helper()
	s.until(fmt.Sprintf("stopped=%v for %s", stopped, names), func() bool {
		found := 0
		for _, p := range below(readProcs(s.t), s.pid) {
			if !strings.Contains(" "+names+" ", " "+p.comm+" ") {
				continue
			}
			found++
			if (p.state == 'T') != stopped {
				return false
			}
		}
		return found > 0
	})
}

// readerProgram answers each input line with a line that differs from the
// input, so that terminal echo cannot look like an answer. Its process name is sh.
const readerProgram = `sh -c 'while read l; do echo "got-$l"; done'`

// converse types the line until the program answers it. It types again and
// again, because input that arrives while masen is not in raw mode is lost.
func converse(t *testing.T, master *os.File, out *procBuf, line string) {
	t.Helper()
	deadline := time.Now().Add(waitLimit)
	for !strings.Contains(out.String(), "got-"+line+"\r") {
		if time.Now().After(deadline) {
			t.Fatalf("no answer to %q\nterminal output:\n%q", line, out.String())
		}
		if _, err := master.WriteString(line + "\n"); err != nil {
			t.Fatalf("writing to the terminal: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (s *jobShell) converse(line string) { s.t.Helper(); converse(s.t, s.master, s.out, line) }

// startReader starts masen with the reader program and returns the masen pid.
// The line must be new in the output.
func (s *jobShell) startReader(line string) int {
	s.t.Helper()
	s.send(masenBin + " " + readerProgram + "\n")
	pid := s.masenPID()
	s.converse(line)
	return pid
}

func TestCtrlZAndForeground(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	before := s.ttyModes("BEFORE")

	s.startReader("first")
	for round := 1; round <= 2; round++ { // a second Ctrl-Z also works
		s.send(ctrlZ)
		s.nextPrompt()
		s.waitStopped("sh", true)
		if got := s.ttyModes(fmt.Sprintf("STOPPED%d", round)); got != before {
			t.Errorf("terminal modes after Ctrl-Z: %q, want %q", got, before)
		}
		s.send("fg\n")
		s.converse(fmt.Sprintf("again%d", round))
	}
	s.send(ctrlC)
	s.nextPrompt()
	if got := s.ttyModes("AFTER"); got != before {
		t.Errorf("terminal modes after Ctrl-C: %q, want %q", got, before)
	}
}

func TestForegroundResumesChildProcess(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	s.send(masenBin + " sh -c 'sleep 600 & wait'\n")
	s.masenPID()
	s.waitStopped("sh sleep", false)
	s.send(ctrlZ)
	s.nextPrompt()
	s.waitStopped("sh sleep", true)
	s.send("fg\n")
	s.waitStopped("sh sleep", false)
	s.send(ctrlC)
	s.nextPrompt()
}

func TestRawProgramKeepsItsModes(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	before := s.ttyModes("BEFORE")
	// isig keeps the signal keys: without it, Ctrl-Z is only an input byte. The
	// echo of the command contains neither RAW_READY nor KEY_k.
	s.send(masenBin + ` sh -c 'stty raw -echo isig; r=READY; echo RAW_$r; key=$(head -c1); echo KEY_$key'` + "\n")
	s.waitCount("RAW_READY", 1)
	s.send(ctrlZ)
	s.nextPrompt()
	s.waitStopped("sh head", true)
	if got := s.ttyModes("STOPPED"); got != before {
		t.Errorf("terminal modes after Ctrl-Z: %q, want %q", got, before)
	}
	s.send("fg\n")
	s.waitStopped("sh head", false)
	s.until("the key to reach the program", func() bool {
		s.send("k") // no Enter: the program is still in raw mode
		return strings.Contains(s.out.String(), "KEY_k")
	})
	s.nextPrompt()
}

func TestKillStoppedJob(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	before := s.ttyModes("BEFORE")
	for i := 0; i < 20; i++ {
		masen := s.startReader(fmt.Sprintf("line%d", i))
		s.send(ctrlZ)
		s.nextPrompt()
		s.waitStopped("sh", true)
		run := append([]procInfo{{pid: masen}}, below(readProcs(t), masen)...)
		s.send("kill %1\n")
		s.nextPrompt()
		s.until("the end of every process of the run", func() bool {
			alive := map[int]bool{}
			for _, p := range readProcs(t) {
				alive[p.pid] = true
			}
			for _, p := range run {
				if alive[p.pid] {
					return false
				}
			}
			return true
		})
		s.send("jobs\n") // lets bash report the end of the job
		s.nextPrompt()
	}
	if got := s.ttyModes("AFTER"); got != before {
		t.Errorf("terminal modes after the runs: %q, want %q", got, before)
	}
}

func TestBackgroundStopsAgain(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	s.startReader("first")
	s.send(ctrlZ)
	s.nextPrompt()
	s.waitStopped("sh", true)
	s.send("bg\n")
	s.nextPrompt()
	// Bash marks the job as running at bg. masen needs the terminal, so it
	// stops again, and then bash reports the job as stopped.
	from := len(s.out.String())
	s.until("the second stop of the job", func() bool {
		s.send("jobs\n")
		s.nextPrompt()
		return strings.Contains(s.out.String()[from:], "Stopped")
	})
	s.waitStopped("sh", true)
	s.send("fg\n")
	s.converse("second")
	s.send(ctrlC)
	s.nextPrompt()
}

// Without a shell, nobody can resume masen. It is the leader of an orphaned
// process group, so the kernel ignores the stop signal.
func TestCtrlZWithoutShell(t *testing.T) {
	e := newEnv(t)
	cmd := exec.Command(masenBin, "sh", "-c", `while read l; do echo "got-$l"; done`)
	cmd.Dir = e.WorkDir
	cmd.Env = []string{"HOME=" + e.Home, "PATH=" + os.Getenv("PATH"), "NO_COLOR=1"}
	master, out, done := startOnTerminal(t, cmd)
	converse(t, master, out, "one")
	master.WriteString(ctrlZ)
	converse(t, master, out, "two") // the program answers only if it runs again
	master.WriteString(ctrlD)
	select {
	case <-done:
	case <-time.After(waitLimit):
		t.Fatal("masen did not end after the end of input")
	}
}

// A program that survives SIGTERM must get raw mode and input again after fg.
func TestSurvivedSignalThenForeground(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	s.send(masenBin + ` sh -c 'trap "" TERM; while read l; do echo "got-$l"; done'` + "\n")
	s.masenPID()
	s.converse("first")
	s.send(ctrlZ)
	s.nextPrompt()
	s.waitStopped("sh", true)
	s.send("kill %1\n")
	s.nextPrompt()
	s.waitStopped("sh", false) // the program runs in the background
	s.send("fg\n")
	s.converse("after")
	s.send(ctrlD)
	s.nextPrompt()
}

// A second SIGCONT in the background must not resume the program.
func TestExtraContInBackground(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	s.startReader("first")
	s.send(ctrlZ)
	s.nextPrompt()
	s.waitStopped("sh", true)
	s.send("bg\n")
	s.nextPrompt()
	from := len(s.out.String())
	s.until("the second stop of the job", func() bool {
		s.send("jobs\n")
		s.nextPrompt()
		return strings.Contains(s.out.String()[from:], "Stopped")
	})
	s.send("kill -CONT %1\n")
	s.nextPrompt()
	// A program that wrongly runs again shows within a few milliseconds. Watch
	// for a time that is much longer than the settle time of masen.
	end := time.Now().Add(700 * time.Millisecond)
	for time.Now().Before(end) {
		for _, p := range below(readProcs(t), s.pid) {
			if p.comm == "sh" && p.state != 'T' {
				t.Fatalf("the program runs again in the background: %+v", p)
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	s.send("fg\n")
	s.converse("second")
	s.send(ctrlC)
	s.nextPrompt()
}

// startReaderWithoutControl starts masen with the reader program. Stdin is a
// terminal that is not the controlling terminal of masen.
func startReaderWithoutControl(t *testing.T, setup func(cmd *exec.Cmd, slave *os.File)) (master *os.File, out *procBuf, done chan error) {
	t.Helper()
	e := newEnv(t)
	cmd := masenOnTerminalCmd(e, "sh", "-c", `while read l; do echo "got-$l"; done`)
	master, slave := openPTY(t)
	t.Cleanup(func() { master.Close() })
	out = &procBuf{}
	copied := make(chan struct{})
	go func() {
		defer close(copied)
		io.Copy(out, master)
	}()
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	setup(cmd, slave)
	if err := cmd.Start(); err != nil {
		slave.Close()
		t.Fatalf("starting %v: %v", cmd.Args, err)
	}
	slave.Close()
	done = make(chan error, 1)
	go func() {
		err := cmd.Wait()
		<-copied
		done <- err
	}()
	t.Cleanup(func() { syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
	return master, out, done
}

func ctrlZThenAnswer(t *testing.T, master *os.File, out *procBuf, done chan error) {
	t.Helper()
	converse(t, master, out, "one")
	master.WriteString(ctrlZ)
	// A line sent at once can reach the program before it stops. The line
	// is new, so only a program that runs again can answer it.
	time.Sleep(500 * time.Millisecond)
	converse(t, master, out, "two")
	master.WriteString(ctrlD)
	select {
	case <-done:
	case <-time.After(waitLimit):
		t.Fatal("masen did not end after the end of input")
	}
}

// A launcher can give masen a terminal on stdin that is not its controlling
// terminal, for example with setsid and no TIOCSCTTY.
func TestCtrlZWithoutControllingTerminal(t *testing.T) {
	master, out, done := startReaderWithoutControl(t, func(cmd *exec.Cmd, _ *os.File) {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	})
	ctrlZThenAnswer(t, master, out, done)
}

// The shell works on terminal A and stdin of masen is terminal B. After Ctrl-Z
// on B, a stop would stay: the shell on A does not see it as a job to resume.
func TestCtrlZWithShellOnOtherTerminal(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	other, otherSlave := openPTY(t)
	t.Cleanup(func() { other.Close(); otherSlave.Close() })
	out := &procBuf{}
	go io.Copy(out, other)
	s.send(masenBin + " " + readerProgram + " <" + otherSlave.Name() + " >" + otherSlave.Name() + " 2>&1\n")
	s.masenPID()
	converse(t, other, out, "one")
	other.WriteString(ctrlZ)
	time.Sleep(500 * time.Millisecond)
	converse(t, other, out, "two")
	other.WriteString(ctrlD)
	s.nextPrompt()
}
