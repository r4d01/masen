//go:build e2e

package e2e

import (
	"bytes"
	"context"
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
)

// procBuf is a buffer that the test can read while masen still writes to it.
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

// procRun is a masen run that was started and not yet waited for.
type procRun struct {
	cmd    *exec.Cmd
	stdout procBuf
	stderr procBuf
	done   chan error
	cancel context.CancelFunc
}

// procStart starts masen in the project folder with the clean environment of
// the harness plus extra host variables, without waiting for it.
func procStart(t *testing.T, e *testEnv, extraEnv []string, args ...string) *procRun {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	p := &procRun{done: make(chan error, 1), cancel: cancel}
	p.cmd = exec.CommandContext(ctx, masenBin, args...)
	p.cmd.Dir = e.Project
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

// procWait waits for masen to end and returns its result.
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

// procAwait waits until cond holds, up to a deadline.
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
	e.writeProfile(t, "default", "env: [GOFLAGS, MISSING_VAR]\n")
	before := listing(t, e.Home)
	host := []string{
		"SECRET_TOKEN=hunter2", "GOFLAGS=-mod=mod", "TERM=xterm-256color", "LANG=C.UTF-8",
		"LC_ALL=C.UTF-8", "TZ=UTC", "AWS_SECRET_ACCESS_KEY=x", "SSH_AUTH_SOCK=/nonexistent",
	}
	r := procRunEnv(t, e, host, "--profile", "default", "env")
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
		// from the host, safe list
		"TERM": "xterm-256color", "LANG": "C.UTF-8", "LC_ALL": "C.UTF-8", "TZ": "UTC",
		"PATH": os.Getenv("PATH"), "NO_COLOR": "1",
		// set by masen
		"HOME": e.Home, "MASEN": "1", "PWD": e.Project,
		"HTTP_PROXY": proxy, "HTTPS_PROXY": proxy, "http_proxy": proxy, "https_proxy": proxy,
		"NO_PROXY": noProxy, "no_proxy": noProxy, "NODE_USE_ENV_PROXY": "1",
		// named by the profile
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
			if err := os.WriteFile(filepath.Join(e.Project, "noexec"), []byte("#!/bin/sh\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			before := listing(t, e.Project)
			homeBefore := listing(t, e.Home)
			r := run(t, e, c.argv...)
			if r.Code != c.code {
				t.Errorf("exit code %d, want %d\nstderr: %s", r.Code, c.code, r.Stderr)
			}
			sameListing(t, e.Project, before)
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
			before := listing(t, e.Project)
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
			sameListing(t, e.Project, before)
		})
	}
}

// procKV parses the "R:key=value" lines of terminal output, which has CRLF
// line ends. Other lines (the summary, which quotes the script) are ignored.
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

// procTerminalScript prints the process relations of the shell and of the
// sandbox's PID 1.
const procTerminalScript = `
if test -t 0; then echo R:stdin_tty=yes; else echo R:stdin_tty=no; fi
if : </dev/tty 2>/dev/null; then echo R:devtty=yes; else echo R:devtty=no; fi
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
	before := listing(t, e.Project)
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
	sameListing(t, e.Project, before)
}

func TestProcNoTerminal(t *testing.T) {
	e := newEnv(t)
	before := listing(t, e.Project)
	r := run(t, e, "sh", "-c", `if test -t 0; then echo tty; else echo notty; fi; if test -t 1; then echo tty; else echo notty; fi`)
	if r.Code != 0 {
		t.Fatalf("exit code %d\nstderr: %s", r.Code, r.Stderr)
	}
	if got := strings.TrimSpace(r.Stdout); got != "notty\nnotty" {
		t.Errorf("output %q, want notty twice", got)
	}
	sameListing(t, e.Project, before)
}

// TIOCSTI containment: see e2e/testdata/ttyprobe. The helper is built with
// CGO_ENABLED=0 into a temporary folder below the system temp folder and
// mounted read-only.
func TestProcTIOCSTIContainment(t *testing.T) {
	bin := t.TempDir()
	build := exec.Command("go", "build", "-trimpath", "-o", filepath.Join(bin, "ttyprobe"), "./testdata/ttyprobe")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building ttyprobe: %v\n%s", err, out)
	}
	e := newEnv(t)
	before := listing(t, e.Project)

	// The terminal the test owns; the number of its /dev/pts entry is the argument.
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
	sameListing(t, e.Project, before)
}

// procLiveSleeps lists host processes whose command line is exactly `sleep arg`.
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
	before := listing(t, e.Project)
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
	sameListing(t, e.Project, before)
}

func TestProcDryRun(t *testing.T) {
	e := newEnv(t)
	before := listing(t, e.Project)
	homeBefore := listing(t, e.Home)
	r := run(t, e, "--dry-run", "sh", "-c", "touch ran-marker; echo program-ran")
	if r.Code != 0 {
		t.Fatalf("exit code %d\nstderr: %s", r.Code, r.Stderr)
	}
	if r.Stdout != "" {
		t.Errorf("stdout is %q, want empty", r.Stdout)
	}
	if !strings.HasPrefix(r.Stderr, "DO NOT MOUNT SENSITIVE DATA") {
		t.Errorf("the warning is missing:\n%s", r.Stderr)
	}
	for _, s := range []string{"Mounts:", "Network:", "Environment (names only):"} {
		if !strings.Contains(r.Stderr, s) {
			t.Errorf("the summary lacks %q:\n%s", s, r.Stderr)
		}
	}
	var bwrapLine string
	for _, l := range strings.Split(r.Stderr, "\n") {
		if strings.HasPrefix(l, "bwrap ") {
			bwrapLine = l
		}
	}
	if bwrapLine == "" || !strings.Contains(bwrapLine, "--unshare-all") {
		t.Errorf("no bwrap command line on stderr:\n%s", r.Stderr)
	}
	sameListing(t, e.Project, before) // the program did not run: no ran-marker
	sameListing(t, e.Home, homeBefore)
}

func TestProcDryRunRefusals(t *testing.T) {
	cases := []struct {
		name string
		args []string
		msg  string
	}{
		{"root mount", []string{"--dry-run", "--mount", "/", "true"}, "refused"},
		{"missing path", []string{"--dry-run", "--mount", "/masen-e2e-missing-path", "true"}, "does not exist"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			before := listing(t, e.Project)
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
			sameListing(t, e.Project, before)
			sameListing(t, e.Home, homeBefore)
		})
	}
}
