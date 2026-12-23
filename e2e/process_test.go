//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// procBuf is a buffer. The test can read it while masen writes to it.
type procBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (p *procBuf) Write(d []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.b.Write(d)
}

func (p *procBuf) String() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.b.String()
}

// procRun is a masen run that started and that the test did not wait for yet.
type procRun struct {
	cmd    *exec.Cmd
	stdout procBuf
	stderr procBuf
	done   chan error
	cancel context.CancelFunc
}

// procStart starts masen in the working directory with the clean environment of
// the harness and extra host variables. It does not wait for masen.
func procStart(t *testing.T, e *testEnv, extraEnv []string, args ...string) *procRun {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	p := &procRun{done: make(chan error, 1), cancel: cancel}
	p.cmd = exec.CommandContext(ctx, masenBin, args...)
	p.cmd.Dir = e.WorkDir
	p.cmd.Env = append([]string{"HOME=" + e.Home, "PATH=" + os.Getenv("PATH"), "NO_COLOR=1"}, extraEnv...)
	p.cmd.Stdout = &p.stdout
	p.cmd.Stderr = &p.stderr
	if err := p.cmd.Start(); err != nil {
		cancel()
		t.Fatalf("starting masen: %v", err)
	}
	go func() { p.done <- p.cmd.Wait() }()
	t.Cleanup(func() { cancel() })
	return p
}

// procWait waits for masen to end and returns the result.
func (p *procRun) wait(t *testing.T) result {
	t.Helper()
	err := <-p.done
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("waiting for masen: %v", err)
		}
		code = ee.ExitCode()
	}
	return result{Code: code, Stdout: p.stdout.String(), Stderr: p.stderr.String()}
}

// procAwait waits until cond is true, or until a deadline.
func procAwait(t *testing.T, what string, d time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// procRunEnv runs masen to the end with extra host variables.
func procRunEnv(t *testing.T, e *testEnv, extraEnv []string, args ...string) result {
	t.Helper()
	return procStart(t, e, extraEnv, args...).wait(t)
}

func TestProcEnvironment(t *testing.T) {
	e := newEnv(t)
	e.writeProject(t, "env: [GOFLAGS, MISSING_VAR]\n")
	before := listing(t, e.Home)
	host := []string{
		"SECRET_TOKEN=hunter2", "GOFLAGS=-mod=mod", "TERM=xterm-256color", "LANG=C.UTF-8",
		"LC_ALL=C.UTF-8", "TZ=UTC", "AWS_SECRET_ACCESS_KEY=x", "SSH_AUTH_SOCK=/nonexistent",
	}
	r := procRunEnv(t, e, host, "env")
	if r.Code != 0 {
		t.Fatalf("exit code %d\nstderr: %s", r.Code, r.Stderr)
	}
	got := map[string]string{}
	for _, l := range strings.Split(strings.TrimSpace(r.Stdout), "\n") {
		k, v, _ := strings.Cut(l, "=")
		got[k] = v
	}
	proxy := "http://127.0.0.1:3128"
	noProxy := "localhost,127.0.0.1,::1"
	want := map[string]string{
		// from the host (safe list)
		"TERM": "xterm-256color", "LANG": "C.UTF-8", "LC_ALL": "C.UTF-8", "TZ": "UTC",
		"PATH": os.Getenv("PATH"), "NO_COLOR": "1",
		// set by masen
		"HOME": e.Home, "MASEN": "1", "PWD": e.WorkDir,
		"HTTP_PROXY": proxy, "HTTPS_PROXY": proxy, "http_proxy": proxy, "https_proxy": proxy,
		"NO_PROXY": noProxy, "no_proxy": noProxy, "NODE_USE_ENV_PROXY": "1",
		// named in the project file
		"GOFLAGS": "-mod=mod",
	}
	for k, v := range want {
		if g, ok := got[k]; !ok || g != v {
			t.Errorf("%s = %q (set: %v), want %q", k, g, ok, v)
		}
	}
	var extra []string
	for k := range got {
		if _, ok := want[k]; !ok {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	if len(extra) > 0 {
		t.Errorf("unexpected variables in the sandbox: %v", extra)
	}
	if strings.Contains(r.Stdout, "hunter2") {
		t.Errorf("a host secret leaked into the sandbox:\n%s", r.Stdout)
	}
	sameListing(t, e.Home, before)
}

func TestProcExitCodes(t *testing.T) {
	cases := []struct {
		name string
		argv []string
		code int
	}{
		{"exit 42", []string{"sh", "-c", "exit 42"}, 42},
		{"SIGTERM", []string{"sh", "-c", "kill -TERM $$"}, 143},
		{"SIGKILL", []string{"sh", "-c", "kill -KILL $$"}, 137},
		{"SIGSEGV", []string{"sh", "-c", "kill -SEGV $$"}, 139},
		{"not executable", []string{"./noexec"}, 126},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			if err := os.WriteFile(filepath.Join(e.WorkDir, "noexec"), []byte("#!/bin/sh\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			before := listing(t, e.WorkDir)
			homeBefore := listing(t, e.Home)
			r := run(t, e, c.argv...)
			if r.Code != c.code {
				t.Errorf("exit code %d, want %d\nstderr: %s", r.Code, c.code, r.Stderr)
			}
			sameListing(t, e.WorkDir, before)
			sameListing(t, e.Home, homeBefore)
		})
	}
}

func TestProcSignalForwarding(t *testing.T) {
	trapScript := func(sig string, code int) string {
		return `trap "exit ` + strconv.Itoa(code) + `" ` + sig + `; echo ready; while :; do sleep 0.1; done`
	}
	cases := []struct {
		name   string
		script string
		sig    syscall.Signal
		code   int
	}{
		{"SIGINT trapped", trapScript("INT", 7), syscall.SIGINT, 7},
		{"SIGHUP trapped", trapScript("HUP", 8), syscall.SIGHUP, 8},
		{"SIGQUIT trapped", trapScript("QUIT", 9), syscall.SIGQUIT, 9},
		{"SIGTERM trapped", trapScript("TERM", 10), syscall.SIGTERM, 10},
		{"SIGTERM untrapped", "echo ready; while :; do sleep 0.1; done", syscall.SIGTERM, 143},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			before := listing(t, e.WorkDir)
			p := procStart(t, e, nil, "sh", "-c", c.script)
			procAwait(t, "the program to print ready", 30*time.Second, func() bool {
				return strings.Contains(p.stdout.String(), "ready")
			})
			if err := p.cmd.Process.Signal(c.sig); err != nil {
				t.Fatal(err)
			}
			r := p.wait(t)
			if r.Code != c.code {
				t.Errorf("exit code %d, want %d\nstderr: %s", r.Code, c.code, r.Stderr)
			}
			sameListing(t, e.WorkDir, before)
		})
	}
}

// procKV parses the "R:key=value" lines of terminal output. The line ends are CRLF.
// It ignores other lines (the summary quotes the script).
func procKV(out string) map[string]string {
	m := map[string]string{}
	for _, l := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if rest, ok := strings.CutPrefix(l, "R:"); ok {
			k, v, _ := strings.Cut(rest, "=")
			m[k] = v
		}
	}
	return m
}

// procTerminalScript prints the process relations of the shell and of
// PID 1 of the sandbox.
const procTerminalScript = `
if test -t 0; then echo R:stdin_tty=yes; else echo R:stdin_tty=no; fi
if ( : </dev/tty ) 2>/dev/null; then echo R:devtty=yes; else echo R:devtty=no; fi
set -- $(sed 's/.*) //' /proc/$$/stat)
echo R:pid=$$
echo R:pgrp=$3
echo R:sid=$4
echo R:ttynr=$5
echo R:tpgid=$6
echo R:sid_cmdline=$(tr '\0' ' ' </proc/$4/cmdline)
set -- $(sed 's/.*) //' /proc/1/stat)
echo R:pid1_sid=$4
echo R:pid1_ttynr=$5
`

func TestProcTerminalLayout(t *testing.T) {
	e := newEnv(t)
	before := listing(t, e.WorkDir)
	var r result
	out := withPTY(t, func(slave *os.File) {
		r = runOptsIn(t, e, runOpts{Stdin: slave, Stdout: slave, Stderr: slave}, "sh", "-c", procTerminalScript)
	})
	if r.Code != 0 {
		t.Fatalf("exit code %d\nterminal output: %q", r.Code, out)
	}
	kv := procKV(out)
	if kv["stdin_tty"] != "yes" {
		t.Errorf("stdin is not a terminal: %q", out)
	}
	if kv["devtty"] != "yes" {
		t.Errorf("/dev/tty does not open: %q", out)
	}
	pid, sid := kv["pid"], kv["sid"]
	if kv["pgrp"] != pid {
		t.Errorf("program pgrp %s, want its own pid %s", kv["pgrp"], pid)
	}
	if sid == "" || sid == pid {
		t.Errorf("program session %q must differ from its pid %q (it must not lead the session)", sid, pid)
	}
	if kv["tpgid"] != pid {
		t.Errorf("terminal foreground group %s, want the program's group %s", kv["tpgid"], pid)
	}
	if kv["ttynr"] == "" || kv["ttynr"] == "0" {
		t.Errorf("program has no controlling terminal (tty_nr %q)", kv["ttynr"])
	}
	if sid == "1" {
		t.Errorf("program is in bubblewrap's session (sid 1), want __init's own session")
	}
	if !strings.Contains(kv["sid_cmdline"], "masen __init") {
		t.Errorf("session leader's command line is %q, want masen __init ...", kv["sid_cmdline"])
	}
	if kv["pid1_ttynr"] != "0" {
		t.Errorf("sandbox PID 1 has tty_nr %q, want 0 (no controlling terminal)", kv["pid1_ttynr"])
	}
	if kv["pid1_sid"] != "1" {
		t.Errorf("sandbox PID 1 is in session %q, want it to lead its own (1)", kv["pid1_sid"])
	}
	sameListing(t, e.WorkDir, before)
}

func TestProcNoTerminal(t *testing.T) {
	e := newEnv(t)
	before := listing(t, e.WorkDir)
	r := run(t, e, "sh", "-c", `if test -t 0; then echo tty; else echo notty; fi; if test -t 1; then echo tty; else echo notty; fi`)
	if r.Code != 0 {
		t.Fatalf("exit code %d\nstderr: %s", r.Code, r.Stderr)
	}
	if got := strings.TrimSpace(r.Stdout); got != "notty\nnotty" {
		t.Errorf("output %q, want notty twice", got)
	}
	sameListing(t, e.WorkDir, before)
}

// TIOCSTI containment: see e2e/testdata/ttyprobe. The test builds the helper with
// CGO_ENABLED=0 in a temporary directory below the system temp directory. It
// mounts the directory read-only.
func TestProcTIOCSTIContainment(t *testing.T) {
	bin := t.TempDir()
	build := exec.Command("go", "build", "-trimpath", "-o", filepath.Join(bin, "ttyprobe"), "./testdata/ttyprobe")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building ttyprobe: %v\n%s", err, out)
	}
	e := newEnv(t)
	before := listing(t, e.WorkDir)

	// The test owns the terminal. The number of its /dev/pts entry is the argument.
	var r result
	var hostPts string
	out := withPTY(t, func(slave *os.File) {
		link, err := os.Readlink("/proc/self/fd/" + strconv.Itoa(int(slave.Fd())))
		if err != nil {
			t.Fatal(err)
		}
		hostPts = strings.TrimPrefix(link, "/dev/pts/")
		r = runOptsIn(t, e, runOpts{Stdin: slave, Stdout: slave, Stderr: slave},
			"--mount", bin+":ro", filepath.Join(bin, "ttyprobe"), hostPts)
	})
	if r.Code != 0 {
		t.Fatalf("exit code %d\nterminal output: %q", r.Code, out)
	}
	kv := procKV(out)
	if kv["started"] != "1" {
		t.Fatalf("the probe did not run: %q", out)
	}
	switch v := kv["tiocsti"]; {
	case v == "read:x":
		t.Logf("TIOCSTI is allowed by this kernel; the byte went to the sandbox's own terminal and was read back from fd 0")
	case strings.HasPrefix(v, "refused:"):
		t.Logf("the kernel refuses TIOCSTI (dev.tty.legacy_tiocsti = 0): %s", v)
	default:
		t.Errorf("TIOCSTI result %q, want read:x or refused:...\noutput: %q", v, out)
	}
	if kv["fds_same"] != "true" {
		t.Errorf("fds 0, 1 and 2 are not the same terminal: %q", out)
	}
	if kv["fd0_is_ctty"] != "true" {
		t.Errorf("fd 0 is not the controlling terminal: %q", out)
	}
	if kv["dev_tty_opens"] != "true" {
		t.Errorf("/dev/tty does not open: %q", out)
	}
	if kv["host_pts_opens"] != "false" {
		t.Errorf("the test's own terminal /dev/pts/%s opens inside the sandbox: %q", hostPts, out)
	}
	sameListing(t, e.WorkDir, before)
}

// procLiveSleeps lists the host processes with the exact command line `sleep arg`.
func procLiveSleeps(arg string) []string {
	want := "sleep\x00" + arg + "\x00"
	paths, _ := filepath.Glob("/proc/[0-9]*/cmdline")
	var pids []string
	for _, p := range paths {
		if b, err := os.ReadFile(p); err == nil && string(b) == want {
			pids = append(pids, filepath.Base(filepath.Dir(p)))
		}
	}
	return pids
}

func TestProcBackgroundProcessDoesNotOutliveRun(t *testing.T) {
	e := newEnv(t)
	before := listing(t, e.WorkDir)
	const arg = "61.4321"
	r := run(t, e, "sh", "-c", "sleep "+arg+" & kill -0 $! && echo running; exit 0")
	if r.Code != 0 {
		t.Fatalf("exit code %d\nstderr: %s", r.Code, r.Stderr)
	}
	if !strings.Contains(r.Stdout, "running") {
		t.Fatalf("the background process did not start: %q", r.Stdout)
	}
	procAwait(t, "the background sleep to be gone", 10*time.Second, func() bool {
		return len(procLiveSleeps(arg)) == 0
	})
	sameListing(t, e.WorkDir, before)
}

func TestProcRunRefusals(t *testing.T) {
	cases := []struct {
		name string
		args []string
		msg  string
	}{
		{"root mount", []string{"--mount", "/", "true"}, "refused"},
		{"missing path", []string{"--mount", "/masen-e2e-missing-path", "true"}, "does not exist"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			before := listing(t, e.WorkDir)
			homeBefore := listing(t, e.Home)
			r := run(t, e, c.args...)
			if r.Code != 125 {
				t.Errorf("exit code %d, want 125\nstderr: %s", r.Code, r.Stderr)
			}
			if !strings.Contains(r.Stderr, c.msg) {
				t.Errorf("stderr lacks %q:\n%s", c.msg, r.Stderr)
			}
			if strings.Contains(r.Stderr, "bwrap ") {
				t.Errorf("a bwrap command line was printed for a refused run:\n%s", r.Stderr)
			}
			sameListing(t, e.WorkDir, before)
			sameListing(t, e.Home, homeBefore)
		})
	}
}

// openIdlePipe returns the read end of a pipe that holds no data and whose
// write end stays open until the test ends. A read of the pipe blocks.
func openIdlePipe(t *testing.T) *os.File {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close(); w.Close() })
	return r
}

// startOnTerminal starts a command that leads a session whose controlling
// terminal is the slave, with the slave as stdout and stderr. The slave is also
// stdin if cmd.Stdin is nil. A command with its own SysProcAttr keeps it, for
// example a session without a controlling terminal. It returns the master side.
// A goroutine collects the output of the terminal.
func startOnTerminal(t *testing.T, cmd *exec.Cmd) (master *os.File, out *procBuf, done chan error) {
	t.Helper()
	master, slave := openPTY(t)
	t.Cleanup(func() { master.Close() })
	out = &procBuf{}
	copied := make(chan struct{})
	go func() {
		defer close(copied)
		io.Copy(out, master) // ends with EIO when all slave sides close
	}()
	cmd.Stdout, cmd.Stderr = slave, slave
	if cmd.Stdin == nil {
		cmd.Stdin = slave
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 1}
	}
	if err := cmd.Start(); err != nil {
		slave.Close()
		t.Fatalf("starting %v: %v", cmd.Args, err)
	}
	slave.Close()
	done = make(chan error, 1)
	go func() {
		err := cmd.Wait()
		// The slave sides are closed, so the copier ends. Report the end of the
		// command only after it, so that the caller reads all the output.
		<-copied
		done <- err
	}()
	t.Cleanup(func() { syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
	return master, out, done
}

func masenOnTerminalCmd(e *testEnv, args ...string) *exec.Cmd {
	cmd := exec.Command(masenBin, args...)
	cmd.Dir = e.WorkDir
	cmd.Env = []string{"HOME=" + e.Home, "PATH=" + os.Getenv("PATH"), "NO_COLOR=1"}
	return cmd
}

// With piped stdin and a terminal on stdout and stderr, the program has no
// controlling terminal, and /dev/tty fails. The terminal stays a terminal.
func TestProcPipedStdinLayout(t *testing.T) {
	e := newEnv(t)
	before := listing(t, e.WorkDir)
	var r result
	out := withPTY(t, func(slave *os.File) {
		r = runOptsIn(t, e, runOpts{Stdin: openIdlePipe(t), Stdout: slave, Stderr: slave}, "sh", "-c",
			procTerminalScript+`
if test -t 1; then echo R:stdout_tty=yes; else echo R:stdout_tty=no; fi
exec 5</proc/$$/fd/1
set -- $(sed 's/.*) //' /proc/$$/stat)
echo R:ttynr_after_open=$5
`)
	})
	if r.Code != 0 {
		t.Fatalf("exit code %d\nterminal output: %q", r.Code, out)
	}
	kv := procKV(out)
	if kv["stdin_tty"] != "no" || kv["stdout_tty"] != "yes" {
		t.Errorf("stdin_tty=%q stdout_tty=%q, want no and yes: %q", kv["stdin_tty"], kv["stdout_tty"], out)
	}
	if kv["devtty"] != "no" {
		t.Errorf("/dev/tty opens: %q", out)
	}
	if kv["ttynr"] != "0" || kv["ttynr_after_open"] != "0" {
		t.Errorf("tty_nr %q before and %q after the open of stdout, want 0", kv["ttynr"], kv["ttynr_after_open"])
	}
	if kv["pgrp"] != kv["pid"] {
		t.Errorf("program pgrp %s, want its own pid %s", kv["pgrp"], kv["pid"])
	}
	sameListing(t, e.WorkDir, before)
}

// winchScript prints R:winch for each SIGWINCH. It waits until the terminal
// has the size 33 rows by 77 columns, and then it ends.
const winchScript = `trap 'echo R:winch' WINCH
echo R:ready
i=0
until test "$(stty size <&2)" = "33 77"; do
	sleep 0.05
	i=$((i+1)); test $i -lt 400 || { echo R:timeout; exit 1; }
done
sleep 0.3
echo R:end
`

// runWinch runs the script on a terminal, resizes the terminal after the
// program is ready, and returns the terminal output. A nil stdin means that the
// terminal is stdin.
func runWinch(t *testing.T, stdin *os.File) string {
	t.Helper()
	cmd := masenOnTerminalCmd(newEnv(t), "sh", "-c", winchScript)
	if stdin != nil {
		cmd.Stdin = stdin
	}
	master, out, done := startOnTerminal(t, cmd)
	procAwait(t, "the program", 30*time.Second, func() bool { return strings.Contains(out.String(), "R:ready") })
	if err := unix.IoctlSetWinsize(int(master.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: 33, Col: 77}); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("masen: %v\noutput: %q", err, out.String())
	}
	return out.String()
}

// A terminal on stdin gives the program the signal for a new window size. With
// piped stdin, the program gets the new size but no signal, because it has no
// controlling terminal.
func TestProcWindowSizeSignal(t *testing.T) {
	t.Run("terminal stdin", func(t *testing.T) {
		out := runWinch(t, nil)
		if !strings.Contains(out, "R:end") || !strings.Contains(out, "R:winch") {
			t.Errorf("want the new size and a signal with terminal stdin: %q", out)
		}
	})
	t.Run("piped stdin", func(t *testing.T) {
		out := runWinch(t, openIdlePipe(t))
		if !strings.Contains(out, "R:end") {
			t.Fatalf("the program did not see the new size: %q", out)
		}
		if strings.Contains(out, "R:winch") {
			t.Errorf("window size signal with piped stdin: %q", out)
		}
	})
}

// processGone reports whether the process ended. A zombie counts as ended.
func processGone(pid int) bool {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return true
	}
	i := bytes.LastIndexByte(b, ')')
	return i >= 0 && len(b) > i+2 && b[i+2] == 'Z'
}

// In a pipeline on a terminal, masen leaves the terminal settings as they are,
// and Ctrl-C ends the whole pipeline although the producer writes nothing.
func TestProcPipelineTerminalAndInterrupt(t *testing.T) {
	e := newEnv(t)
	const arg = "62.8765"
	script := `sh -c 'echo $$ > producer.pid; exec sleep 60' | "$MASEN" sh -c 'echo R:up; sleep ` + arg + ` & wait'`
	cmd := exec.Command("sh", "-c", script)
	cmd.Dir = e.WorkDir
	cmd.Env = []string{"HOME=" + e.Home, "PATH=" + os.Getenv("PATH"), "NO_COLOR=1", "MASEN=" + masenBin}
	cmd.Stdin = openIdlePipe(t) // not used: only the pipeline inside has stdin
	master, out, done := startOnTerminal(t, cmd)

	// A new terminal has the default settings that the host terminal must keep.
	refMaster, _ := openPTY(t)
	t.Cleanup(func() { refMaster.Close() })
	want, err := unix.IoctlGetTermios(int(refMaster.Fd()), unix.TCGETS)
	if err != nil {
		t.Fatal(err)
	}
	checkSettings := func(when string) {
		t.Helper()
		got, err := unix.IoctlGetTermios(int(master.Fd()), unix.TCGETS)
		if err != nil {
			t.Fatal(err)
		}
		if *got != *want {
			t.Errorf("terminal settings changed %s:\nwant %+v\ngot  %+v", when, want, got)
		}
	}

	procAwait(t, "the program", 30*time.Second, func() bool { return strings.Contains(out.String(), "R:up") })
	checkSettings("during the run")
	raw, err := os.ReadFile(filepath.Join(e.WorkDir, "producer.pid"))
	if err != nil {
		t.Fatal(err)
	}
	producer, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := master.Write([]byte{3}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatalf("Ctrl-C did not end the pipeline: %q", out.String())
	}
	procAwait(t, "the producer to end", 10*time.Second, func() bool { return processGone(producer) })
	procAwait(t, "the sandboxed program to end", 10*time.Second, func() bool { return len(procLiveSleeps(arg)) == 0 })
	checkSettings("after the run")
}

// backgroundHelperEnv makes the test binary run TestProcBackgroundHelper as a
// session leader, with the terminal as its controlling terminal.
const backgroundHelperEnv = "MASEN_E2E_BACKGROUND_HELPER"

// TestProcBackgroundHelper is not a test. The parent test runs it in a new
// session. It starts masen in a background process group with stdin from
// /dev/null, and it waits for masen with WUNTRACED. It prints how masen ended.
func TestProcBackgroundHelper(t *testing.T) {
	bin := os.Getenv(backgroundHelperEnv)
	if bin == "" {
		t.Skip("runs only as the helper of TestProcBackgroundJobFinishes")
	}
	e := newEnv(t)
	cmd := exec.Command(bin, "echo", "from-background")
	cmd.Dir = e.WorkDir
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.Env = []string{"HOME=" + e.Home, "PATH=" + os.Getenv("PATH"), "NO_COLOR=1"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	timer := time.AfterFunc(15*time.Second, func() { syscall.Kill(-pid, syscall.SIGKILL) })
	defer timer.Stop()
	var ws syscall.WaitStatus
	if _, err := syscall.Wait4(pid, &ws, syscall.WUNTRACED, nil); err != nil {
		t.Fatal(err)
	}
	switch {
	case ws.Stopped():
		stopSignal := ws.StopSignal()
		// Kill the stopped process, so that it does not stay behind.
		syscall.Kill(-pid, syscall.SIGKILL)
		syscall.Kill(-pid, syscall.SIGCONT)
		syscall.Wait4(pid, &ws, 0, nil)
		os.Stdout.WriteString("R:stopped=" + stopSignal.String() + "\n")
	case ws.Exited():
		os.Stdout.WriteString("R:exited=" + strconv.Itoa(ws.ExitStatus()) + "\n")
	default:
		os.Stdout.WriteString("R:other=" + ws.Signal().String() + "\n")
	}
}

// With stdin from /dev/null and output on the terminal, masen is not the
// foreground process group when it is a background job. It must not stop on a
// terminal call, and it must exit with the code of the program.
func TestProcBackgroundJobFinishes(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, "-test.run=^TestProcBackgroundHelper$")
	cmd.Env = append(os.Environ(), backgroundHelperEnv+"="+masenBin)
	_, out, done := startOnTerminal(t, cmd)
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		t.Fatalf("helper did not end\nterminal output: %q", out.String())
	}
	kv := procKV(out.String())
	if kv["exited"] != "0" {
		t.Errorf("masen did not exit with 0 (exited=%q stopped=%q other=%q)\nterminal output: %q",
			kv["exited"], kv["stopped"], kv["other"], out.String())
	}
	if !strings.Contains(out.String(), "from-background") {
		t.Errorf("program output missing: %q", out.String())
	}
}

// stoppedBelow reports whether a process of the run is stopped.
func stoppedBelow(t *testing.T, pid int) bool {
	t.Helper()
	for _, p := range below(readProcs(t), pid) {
		if p.state == 'T' {
			return true
		}
	}
	return false
}

// With redirected stdin, SIGCONT to masen resumes a program that stopped
// itself. SIGTERM and then SIGCONT end the run, and the script does not go on.
func TestProcForwardsSIGCONT(t *testing.T) {
	const script = `echo ready; kill -STOP $$; echo continued; exit 42`
	cases := []struct {
		name string
		sigs []syscall.Signal
		code int
		cont bool
	}{
		{"SIGCONT", []syscall.Signal{syscall.SIGCONT}, 42, true},
		{"SIGTERM then SIGCONT", []syscall.Signal{syscall.SIGTERM, syscall.SIGCONT}, 143, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			p := procStart(t, e, nil, "sh", "-c", script)
			pid := p.cmd.Process.Pid
			procAwait(t, "the program to stop", 30*time.Second, func() bool {
				return strings.Contains(p.stdout.String(), "ready") && stoppedBelow(t, pid)
			})
			for _, s := range c.sigs {
				if err := p.cmd.Process.Signal(s); err != nil {
					t.Fatal(err)
				}
			}
			r := p.wait(t)
			if r.Code != c.code {
				t.Errorf("exit code %d, want %d\nstderr: %s", r.Code, c.code, r.Stderr)
			}
			if got := strings.Contains(r.Stdout, "continued"); got != c.cont {
				t.Errorf("program continued: %v, want %v", got, c.cont)
			}
		})
	}
}
