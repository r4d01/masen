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
	s.untilWithin(waitLimit, what, cond)
}

// untilWithin waits for cond with a deadline of limit. A test uses a short
// limit for a step that fails without its fix, so that the failure is quick.
func (s *jobShell) untilWithin(limit time.Duration, what string, cond func() bool) {
	s.t.Helper()
	deadline := time.Now().Add(limit)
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
	s.nextPromptWithin(waitLimit)
}

func (s *jobShell) nextPromptWithin(limit time.Duration) {
	s.t.Helper()
	s.prompts++
	s.untilWithin(limit, "the shell prompt", func() bool { return strings.Count(s.out.String(), shellPrompt) >= s.prompts })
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
	ctrlZThenAnswer(t, master, out, done)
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

// ctrlZThenAnswer types Ctrl-Z and checks that the program still answers.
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
	e := newEnv(t)
	cmd := masenOnTerminalCmd(e, "sh", "-c", `while read l; do echo "got-$l"; done`)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	master, out, done := startOnTerminal(t, cmd)
	ctrlZThenAnswer(t, master, out, done)
}

// The shell works on terminal A and stdin of masen is terminal B. After Ctrl-Z
// on B, the shell sees the stopped job, but its fg gives the job terminal A and
// not terminal B, so masen would stop again.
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

// The shell ends while the job is stopped, and the terminal closes. No shell
// can give the terminal back, and the program ignores SIGHUP. masen must
// resume the program and end when the program loses its terminal.
func TestClosedTerminalDuringSuspend(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	s.send(masenBin + ` sh -c 'trap "" HUP; while read l; do echo "got-$l"; done'` + "\n")
	pid := s.masenPID()
	t.Cleanup(func() { syscall.Kill(-pid, syscall.SIGKILL) })
	s.converse("one")
	s.master.WriteString(ctrlZ)
	s.nextPrompt() // the shell shows the stopped job
	syscall.Kill(s.pid, syscall.SIGKILL)
	s.master.Close()
	s.until("the end of masen", func() bool {
		for _, p := range readProcs(t) {
			if p.pid == pid && p.state != 'Z' {
				return false
			}
		}
		return true
	})
}

// tickProgram appends a line to the file ticks every 50 ms. After Ctrl-Z, the
// size of the file shows whether the program ran.
const tickProgram = `sh -c 'while :; do echo x >> ticks; sleep 0.05; done'`

func ticksSize(t *testing.T, e *testEnv) int64 {
	t.Helper()
	fi, err := os.Stat(filepath.Join(e.WorkDir, "ticks"))
	if err != nil {
		return 0
	}
	return fi.Size()
}

// waitGrowth waits until the file ticks grows.
func (s *jobShell) waitGrowth(e *testEnv) {
	s.t.Helper()
	from := ticksSize(s.t, e)
	s.until("the program to write", func() bool { return ticksSize(s.t, e) > from })
}

// requireFrozen fails if the file ticks changes during d.
func requireFrozen(t *testing.T, e *testEnv, d time.Duration) {
	t.Helper()
	size := ticksSize(t, e)
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if got := ticksSize(t, e); got != size {
			t.Fatalf("the program changed a file while the job was stopped: %d bytes, then %d", size, got)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func procState(t *testing.T, pid int) byte {
	t.Helper()
	for _, p := range readProcs(t) {
		if p.pid == pid {
			return p.state
		}
	}
	return 0
}

// With redirected stdin, Ctrl-Z stops the program too, and fg resumes it.
func TestRedirectedCtrlZStopsProgram(t *testing.T) {
	for _, tc := range []struct{ name, prefix, redirect string }{
		{"dev-null", "", " </dev/null"},
		{"pipe", "sleep 600 | ", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			s := startJobShell(t, e)
			s.send(tc.prefix + masenBin + " " + tickProgram + tc.redirect + "\n")
			s.masenPID()
			s.waitGrowth(e)
			for round := 0; round < 2; round++ {
				s.send(ctrlZ)
				s.nextPrompt()
				requireFrozen(t, e, 700*time.Millisecond)
				s.send("fg\n")
				s.waitGrowth(e)
			}
			s.send(ctrlC)
			s.nextPrompt()
		})
	}
}

// After bg the program runs in the background, and kill ends every process.
func TestRedirectedBackgroundAndKill(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	s.send(masenBin + " " + tickProgram + " </dev/null\n")
	masen := s.masenPID()
	s.waitGrowth(e)
	s.send(ctrlZ)
	s.nextPrompt()
	requireFrozen(t, e, 300*time.Millisecond)
	s.send("bg\n")
	s.nextPrompt()
	s.waitGrowth(e)
	run := append([]procInfo{{pid: masen}}, below(readProcs(t), masen)...)
	s.send("kill %1\n")
	s.nextPrompt()
	s.waitEnded(run)
}

// kill on a stopped job leaves no process of the run.
func TestRedirectedKillStoppedJob(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	s.send(masenBin + " " + tickProgram + " </dev/null\n")
	masen := s.masenPID()
	s.waitGrowth(e)
	run := append([]procInfo{{pid: masen}}, below(readProcs(t), masen)...)
	s.send(ctrlZ)
	s.nextPrompt()
	s.send("kill %1\n")
	s.nextPrompt()
	s.waitEnded(run)
}

const selfStopProgram = `sh -c 'kill -STOP $$; echo AFTER > after'`

// A program that stopped itself sends no report. masen stops after the time
// limit.
func TestRedirectedCtrlZAfterSelfStop(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	s.send(masenBin + " " + selfStopProgram + " </dev/null\n")
	masen := s.masenPID()
	s.waitStopped("sh", true)
	s.send(ctrlZ)
	s.nextPrompt()
	if st := procState(t, masen); st != 'T' {
		t.Errorf("masen state %q, want T", st)
	}
	s.send("kill -9 %1; kill -CONT %1\n")
	s.nextPrompt()
}

// A program that stops itself stays stopped.
func TestRedirectedSelfStopStays(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	s.send(masenBin + " " + selfStopProgram + " </dev/null\n")
	masen := s.masenPID()
	s.waitStopped("sh", true)
	time.Sleep(time.Second)
	if _, err := os.Stat(filepath.Join(e.WorkDir, "after")); err == nil {
		t.Error("the program continued after its own stop")
	}
	s.waitStopped("sh", true)
	syscall.Kill(masen, syscall.SIGKILL)
	s.nextPrompt()
}

// SIGTERM while masen waits for the report: masen does not stop, and the signal
// ends the run. The program stopped itself, so no report arrives.
func TestRedirectedSignalDuringWait(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	s.send(masenBin + " " + selfStopProgram + " </dev/null\n")
	masen := s.masenPID()
	s.waitStopped("sh", true)
	s.send(ctrlZ)
	time.Sleep(100 * time.Millisecond) // masen waits 500 ms for the report
	syscall.Kill(masen, syscall.SIGTERM)
	s.until("the end of masen", func() bool {
		st := procState(t, masen)
		if st == 'T' {
			t.Fatal("masen stopped after SIGTERM")
		}
		return st == 0
	})
	s.nextPrompt()
}

// A producer that ignores SIGTSTP does not stop. masen stops, and the producer
// continues.
func TestRedirectedPipelineIgnoresStop(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	s.send(`(trap "" TSTP; exec sleep 600) | ` + masenBin + " " + tickProgram + "\n")
	masen := s.masenPID()
	s.waitGrowth(e)
	s.send(ctrlZ)
	s.until("the stop of masen", func() bool { return procState(t, masen) == 'T' })
	for _, p := range below(readProcs(t), s.pid) {
		if p.comm == "sleep" && p.ppid == s.pid && p.state == 'T' {
			t.Errorf("the producer stopped: %+v", p)
		}
	}
	requireFrozen(t, e, 500*time.Millisecond)
	syscall.Kill(-masen, syscall.SIGKILL)
}

// Without a shell, nobody can resume masen, so the program continues.
func TestRedirectedCtrlZWithoutShell(t *testing.T) {
	e := newEnv(t)
	null, err := os.Open("/dev/null")
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	cmd := masenOnTerminalCmd(e, "sh", "-c", "while :; do echo x >> ticks; sleep 0.05; done")
	cmd.Stdin = null
	master, _, done := startOnTerminal(t, cmd)
	deadline := time.Now().Add(waitLimit)
	for ticksSize(t, e) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	master.WriteString(ctrlZ)
	time.Sleep(time.Second) // more than the time limits of masen
	size := ticksSize(t, e)
	for ticksSize(t, e) == size {
		if time.Now().After(deadline) {
			t.Fatal("the program did not continue")
		}
		time.Sleep(10 * time.Millisecond)
	}
	syscall.Kill(cmd.Process.Pid, syscall.SIGTERM)
	select {
	case <-done:
	case <-time.After(waitLimit):
		t.Fatal("masen did not end")
	}
}

// If masen starts with SIGTSTP ignored, Ctrl-Z changes nothing: masen and the
// program continue.
func TestRedirectedCtrlZIgnored(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	s.send(`(trap "" TSTP; exec ` + masenBin + " " + tickProgram + ") </dev/null\n")
	masen := s.masenPID()
	s.waitGrowth(e)
	s.send(ctrlZ)
	time.Sleep(time.Second) // more than the time limit of masen
	if st := procState(t, masen); st == 'T' {
		t.Error("masen stopped although SIGTSTP was ignored")
	}
	s.waitGrowth(e)
	syscall.Kill(masen, syscall.SIGTERM)
	s.nextPrompt()
}

// fillProgram causes one refused request, fills the stderr pipe and ends with
// exit code 7. masen then has messages for a pipe that nobody reads.
const fillProgram = `exec 3<>/dev/tcp/127.0.0.1/3128
printf 'CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n' >&3
head -n1 <&3 >/dev/null
timeout 1 head -c 9000000 /dev/zero >&2
exit 7
`

// After the program ended, masen waits for the reader of a full stderr pipe.
// Ctrl-Z stops masen. After fg, masen writes its messages when the reader
// continues, and the exit code stays.
func TestRedirectedCtrlZAfterRun(t *testing.T) {
	e := newEnv(t)
	if err := os.WriteFile(filepath.Join(e.WorkDir, "fill.sh"), []byte(fillProgram), 0o600); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(e.WorkDir, "go")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	s := startJobShell(t, e)
	s.send("set -o pipefail\n") // then fg returns the status of masen
	s.nextPrompt()
	s.send(masenBin + " bash fill.sh </dev/null 2>&1 | (read x < go; cat > reader.out)\n")
	masen := s.masenPID()
	s.until("the end of the program", func() bool {
		for _, p := range below(readProcs(t), masen) {
			if p.comm == "bwrap" {
				return false
			}
		}
		return true
	})
	// No state shows that masen waits to write. The wait after the end of the
	// program is only a few steps, so a short time is enough.
	time.Sleep(300 * time.Millisecond)
	s.send(ctrlZ)
	s.nextPromptWithin(3 * time.Second)
	if st := procState(t, masen); st != 'T' {
		t.Fatalf("masen state %q, want T", st)
	}
	s.send("fg; echo rc=$?\n")
	s.until("the continuation of masen", func() bool { return procState(t, masen) != 'T' })
	w, err := os.OpenFile(fifo, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	w.WriteString("\n")
	w.Close()
	s.nextPrompt()
	if !strings.Contains(s.out.String(), "rc=7") {
		t.Errorf("the exit code changed\n%q", s.out.String())
	}
	msgs, err := os.ReadFile(filepath.Join(e.WorkDir, "reader.out"))
	if err != nil || !strings.Contains(string(msgs), "example.com") {
		t.Errorf("masen did not write its messages: %v %.200q", err, msgs)
	}
}

// A second Ctrl-Z during the wait for the report does not stop the run again
// after fg. A new Ctrl-Z after fg still works.
func TestRedirectedSecondCtrlZDuringWait(t *testing.T) {
	e := newEnv(t)
	s := startJobShell(t, e)
	s.send(masenBin + " sh -c 'kill -STOP $$; sleep 600' </dev/null\n")
	masen := s.masenPID()
	s.waitStopped("sh", true)
	s.send(ctrlZ)
	time.Sleep(100 * time.Millisecond) // the report wait of masen lasts 500 ms
	s.send(ctrlZ)
	s.nextPrompt()
	s.until("the stop of masen", func() bool { return procState(t, masen) == 'T' })
	s.send("fg\n")
	s.untilWithin(3*time.Second, "the continuation of masen", func() bool { return procState(t, masen) != 'T' })
	deadline := time.Now().Add(1500 * time.Millisecond) // longer than the report wait
	for time.Now().Before(deadline) {
		if procState(t, masen) == 'T' {
			t.Fatal("the second Ctrl-Z stopped the run again")
		}
		time.Sleep(10 * time.Millisecond)
	}
	s.send(ctrlZ)
	s.nextPrompt()
	s.until("the stop of masen", func() bool { return procState(t, masen) == 'T' })
	syscall.Kill(-masen, syscall.SIGKILL)
}

// waitEnded waits until no process of run exists.
func (s *jobShell) waitEnded(run []procInfo) {
	s.t.Helper()
	s.until("the end of every process of the run", func() bool {
		alive := map[int]bool{}
		for _, p := range readProcs(s.t) {
			alive[p.pid] = true
		}
		for _, p := range run {
			if alive[p.pid] {
				return false
			}
		}
		return true
	})
}
