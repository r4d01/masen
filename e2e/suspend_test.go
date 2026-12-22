//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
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

// startCat starts "masen cat", types a line and waits until cat copies it. The
// line must be new in the output.
func (s *jobShell) startCat(line string) int {
	s.t.Helper()
	s.send(masenBin + " cat\n")
	pid := s.masenPID()
	s.send(line + "\n")
	s.waitCount(line, 2) // the terminal echo and the output of cat
	return pid
}

func TestCtrlZAndForeground(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	before := s.ttyModes("BEFORE")

	s.startCat("first")
	for round := 1; round <= 2; round++ { // a second Ctrl-Z also works
		s.send(ctrlZ)
		s.nextPrompt()
		s.waitStopped("cat", true)
		if got := s.ttyModes(fmt.Sprintf("STOPPED%d", round)); got != before {
			t.Errorf("terminal modes after Ctrl-Z: %q, want %q", got, before)
		}
		s.send("fg\n")
		line := fmt.Sprintf("again%d", round)
		s.send(line + "\n")
		s.waitCount(line, 2)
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
	s.send(masenBin + " sh -c 'stty raw -echo; echo READY_RAW; head -c1; echo GOT_KEY'\n")
	s.waitCount("READY_RAW", 2) // the command line of the shell and the output
	s.send(ctrlZ)
	s.nextPrompt()
	if got := s.ttyModes("STOPPED"); got != before {
		t.Errorf("terminal modes after Ctrl-Z: %q, want %q", got, before)
	}
	s.send("fg\n")
	s.send("k") // no Enter: the program is still in raw mode
	s.waitCount("GOT_KEY", 2)
	s.nextPrompt()
}

func TestKillStoppedJob(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	before := s.ttyModes("BEFORE")
	for i := 0; i < 20; i++ {
		masen := s.startCat(fmt.Sprintf("line%d", i))
		s.send(ctrlZ)
		s.nextPrompt()
		s.waitStopped("cat", true)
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
	s.startCat("first")
	s.send(ctrlZ)
	s.nextPrompt()
	s.waitStopped("cat", true)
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
	s.waitStopped("cat", true)
	s.send("fg\n")
	s.send("second\n")
	s.waitCount("second", 2)
	s.send(ctrlC)
	s.nextPrompt()
}

// Without a shell, nobody can resume masen. It is the leader of an orphaned
// process group, so the kernel ignores the stop signal.
func TestCtrlZWithoutShell(t *testing.T) {
	e := newEnv(t)
	cmd := exec.Command(masenBin, "cat")
	cmd.Dir = e.WorkDir
	cmd.Env = []string{"HOME=" + e.Home, "PATH=" + os.Getenv("PATH"), "NO_COLOR=1"}
	master, out, done := startOnTerminal(t, cmd)
	wait := func(text string, n int) {
		t.Helper()
		deadline := time.Now().Add(waitLimit)
		for strings.Count(out.String(), text) < n {
			if time.Now().After(deadline) {
				t.Fatalf("timeout while waiting for %d x %q in %q", n, text, out.String())
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	master.WriteString("one\n")
	wait("one", 2)
	master.WriteString(ctrlZ)
	master.WriteString("two\n") // cat gets it only if the program runs again
	wait("two", 2)
	master.WriteString(ctrlD)
	select {
	case <-done:
	case <-time.After(waitLimit):
		t.Fatal("masen did not end after the end of input")
	}
}
