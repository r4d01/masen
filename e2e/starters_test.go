//go:build e2e

package e2e

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/r4d01/masen/internal/profile"
)

// startTerm is a pseudo-terminal whose master output is collected while the
// test writes keys to it. withPTY can't be used: it returns the output only at
// the end.
type startTerm struct {
	master *os.File
	slave  *os.File
	buf    procBuf
	done   chan struct{} // closed when the copier has finished
}

func startPTY(t *testing.T) *startTerm {
	t.Helper()
	master, slave := openPTY(t)
	tm := &startTerm{master: master, slave: slave, done: make(chan struct{})}
	go func() {
		defer close(tm.done)
		io.Copy(&tm.buf, master) // ends with EIO when the slave side is gone, or the master is closed
	}()
	t.Cleanup(func() {
		slave.Close()
		master.Close()
		<-tm.done
	})
	return tm
}

// output is for polling while masen runs: procBuf reads under the lock the
// copier's writes hold. Use finish for the output after masen has exited.
func (tm *startTerm) output() string { return tm.buf.String() }

// finish closes the slave, waits for the copier to see end of file (closing the
// master if that takes more than 5 seconds) and returns the whole output. The
// copier has finished when it returns, so nothing writes to the buffer any more.
func (tm *startTerm) finish(t *testing.T) string {
	t.Helper()
	tm.slave.Close()
	select {
	case <-tm.done:
	case <-time.After(5 * time.Second):
		tm.master.Close()
		<-tm.done
	}
	return tm.buf.String()
}

// startAwait waits until the master's output contains text.
func startAwait(t *testing.T, tm *startTerm, what, text string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(tm.output(), text) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s (%q); output so far:\n%q", what, text, tm.output())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (tm *startTerm) send(t *testing.T, s string) {
	t.Helper()
	if _, err := tm.master.WriteString(s); err != nil {
		t.Fatalf("writing %q to the terminal: %v", s, err)
	}
}

// startRun is one `masen --init` on a terminal.
type startRun struct {
	cmd    *exec.Cmd
	done   chan error
	seen   string // file the editor script copies the text to
	record string // file the editor script records its arguments in
	tmp    string // TMPDIR
}

func startInit(t *testing.T, e *testEnv, tm *startTerm) *startRun {
	t.Helper()
	return startIn(t, e, e.Project, tm, nil, "--init")
}

// startIn runs masen with args in dir on the terminal. extraEnv follows the
// usual environment, so a later EDITOR= wins.
func startIn(t *testing.T, e *testEnv, dir string, tm *startTerm, extraEnv []string, args ...string) *startRun {
	t.Helper()
	sd, tmp := t.TempDir(), t.TempDir()
	r := &startRun{seen: filepath.Join(sd, "seen"), record: filepath.Join(sd, "record"), tmp: tmp}
	ed := editScript(t, sd, "cp \"$last\" '"+r.seen+"'")
	r.cmd = exec.Command(masenBin, args...)
	r.cmd.Dir = dir
	r.cmd.Env = append([]string{"HOME=" + e.Home, "PATH=" + os.Getenv("PATH"), "NO_COLOR=1", "EDITOR=" + ed, "TMPDIR=" + tmp}, extraEnv...)
	r.cmd.Stdin, r.cmd.Stdout, r.cmd.Stderr = tm.slave, tm.slave, tm.slave
	r.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := r.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	r.done = make(chan error, 1)
	go func() { r.done <- r.cmd.Wait() }()
	t.Cleanup(func() {
		r.cmd.Process.Kill()
		select {
		case <-r.done:
		default:
		}
	})
	return r
}

// wait returns the exit code.
func (r *startRun) wait(t *testing.T, tm *startTerm) int {
	t.Helper()
	select {
	case err := <-r.done:
		if err == nil {
			return 0
		}
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("waiting for masen: %v", err)
		}
		return ee.ExitCode()
	case <-time.After(runTimeout):
		r.cmd.Process.Kill()
		t.Fatalf("masen --init timed out after %v; output:\n%q", runTimeout, tm.finish(t))
		return -1
	}
}

func TestStartClaude(t *testing.T) {
	e := newEnv(t)
	tm := startPTY(t)
	r := startInit(t, e, tm)

	startAwait(t, tm, "the menu title", "masen: new profile ")
	startAwait(t, tm, "the Claude row", "Claude")
	tm.send(t, " ")
	tm.send(t, "\r")
	// The menu flushes typed-ahead input when it closes, so wait for the prompt.
	startAwait(t, tm, "the save prompt", "save it unchanged? [y/N] ")
	tm.send(t, "y\n")
	if code := r.wait(t, tm); code != 0 {
		t.Fatalf("exit %d; output:\n%q", code, tm.finish(t))
	}
	out := tm.finish(t)

	files, _ := filepath.Glob(filepath.Join(e.Profile, "project-*.yaml"))
	if len(files) != 1 {
		t.Fatalf("want one project-*.yaml, found %v; output:\n%q", files, out)
	}
	if !strings.Contains(out, "saved "+files[0]) {
		t.Errorf("no saved line naming %s in %q", files[0], out)
	}
	seen, err := os.ReadFile(r.seen)
	if err != nil {
		t.Fatalf("the editor did not run: %v", err)
	}
	if want := profile.StarterText(e.Project, []string{"Claude"}); !bytes.Equal(seen, want) {
		t.Errorf("editor saw:\n%s\nwant:\n%s", seen, want)
	}
	editPerm(t, files[0], 0o600)
	editEmpty(t, r.tmp)

	// The starter's mount paths, so the missing-path check passes.
	proj := regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(e.Project, "-")
	session := filepath.Join(e.Home, ".claude/projects/"+proj)
	for _, d := range []string{".local/share/claude", ".local/bin", ".claude"} {
		if err := os.MkdirAll(filepath.Join(e.Home, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{".local/bin/claude", ".claude/.credentials.json", ".claude.json", ".claude/settings.json"} {
		if err := os.WriteFile(filepath.Join(e.Home, f), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	d := run(t, e, "--dry-run", "true")
	if d.Code != 125 || !strings.Contains(d.Stderr, session) || !strings.Contains(d.Stderr, "mkdir -p "+session) {
		t.Errorf("dry run without the session folder: exit %d, want 125 naming %s with its mkdir -p fix\nstderr: %s", d.Code, session, d.Stderr)
	}
	if err := os.MkdirAll(session, 0o700); err != nil {
		t.Fatal(err)
	}
	d = run(t, e, "--dry-run", "true")
	if d.Code != 0 {
		t.Fatalf("dry run exit %d\nstderr: %s", d.Code, d.Stderr)
	}
	for _, h := range []string{"api.anthropic.com", "platform.claude.com", "claude.ai"} {
		if !strings.Contains(d.Stdout+d.Stderr, h) {
			t.Errorf("summary lacks %s:\n%s%s", h, d.Stdout, d.Stderr)
		}
	}
}

func TestStartEsc(t *testing.T) {
	e := newEnv(t)
	tm := startPTY(t)
	before, err := unix.IoctlGetTermios(int(tm.slave.Fd()), unix.TCGETS)
	if err != nil {
		t.Fatal(err)
	}
	homeBefore := listing(t, e.Home)
	r := startInit(t, e, tm)

	startAwait(t, tm, "the menu title", "masen: new profile ")
	startAwait(t, tm, "the Claude row", "Claude")
	tm.send(t, "\x1b")
	if code := r.wait(t, tm); code != 125 {
		t.Fatalf("exit %d, want 125; output:\n%q", code, tm.finish(t))
	}
	after, err := unix.IoctlGetTermios(int(tm.slave.Fd()), unix.TCGETS)
	if err != nil {
		t.Fatal(err)
	}
	out := tm.finish(t)
	if !strings.Contains(out, "cancelled; ") || !strings.Contains(out, " not changed") {
		t.Errorf("no cancelled line in %q", out)
	}
	if _, err := os.Stat(r.record); err == nil {
		t.Error("the editor ran")
	}
	sameListing(t, e.Home, homeBefore)
	editEmpty(t, r.tmp)
	if *before != *after {
		t.Errorf("termios changed:\nbefore: %+v\nafter:  %+v", *before, *after)
	}
}
