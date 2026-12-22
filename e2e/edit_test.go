//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// editRun runs masen in dir with EDITOR and TMPDIR set. The only other variables are
// HOME, PATH and NO_COLOR. VISUAL is not set, so the editor of the host cannot enter.
func editRun(t *testing.T, e *testEnv, dir string, env []string, args ...string) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, masenBin, args...)
	cmd.Dir = dir
	cmd.Env = append([]string{"HOME=" + e.Home, "PATH=" + os.Getenv("PATH"), "NO_COLOR=1"}, env...)
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err := cmd.Run()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("running masen: %v", err)
		}
		code = ee.ExitCode()
	}
	if ctx.Err() != nil {
		t.Fatalf("masen %v timed out after %v\nstderr: %s", args, runTimeout, se.String())
	}
	return result{Code: code, Stdout: so.String(), Stderr: se.String()}
}

// editScript writes an executable editor script in dir. It records its
// arguments in dir/record. Then it runs body ($last is the copy to edit).
func editScript(t *testing.T, dir, body string) string {
	t.Helper()
	p := filepath.Join(dir, "editor.sh")
	src := "#!/bin/sh\nprintf '%s\\n' \"$@\" >> '" + filepath.Join(dir, "record") + "'\n" +
		"for last; do :; done\n" + body + "\n"
	if err := os.WriteFile(p, []byte(src), 0o700); err != nil {
		t.Fatal(err)
	}
	return p
}

// editEmpty fails unless dir has no entries.
func editEmpty(t *testing.T, dir string) {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != 0 {
		var names []string
		for _, en := range ents {
			names = append(names, en.Name())
		}
		t.Errorf("%s is not empty: %v", dir, names)
	}
}

func editPerm(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != want {
		t.Errorf("%s has mode %v, want %v", path, fi.Mode().Perm(), want)
	}
}

const editYAML = "mounts:\n  ~/data: ro\n"

func TestEditNewDefaultProject(t *testing.T) {
	e := newEnv(t)
	if err := os.RemoveAll(filepath.Join(e.Home, ".config")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(e.Home, "data"), 0o700); err != nil {
		t.Fatal(err)
	}
	sd, tmp := t.TempDir(), t.TempDir()
	ed := editScript(t, sd, "printf 'mounts:\\n  ~/data: ro\\n' > \"$last\"")
	env := []string{"EDITOR=" + ed, "TMPDIR=" + tmp}
	r := editRun(t, e, e.WorkDir, env, "--edit")
	if r.Code != 125 || r.Stdout != "" || r.Stderr != "masen: no project file for "+e.WorkDir+"; create one with masen --import SOURCE\n" {
		t.Fatalf("edit without a project file: exit %d, stdout %q, stderr %q", r.Code, r.Stdout, r.Stderr)
	}
	if _, err := os.Stat(filepath.Join(e.Home, ".config")); !os.IsNotExist(err) {
		t.Errorf("~/.config was created: %v", err)
	}
	editEmpty(t, tmp)
	if err := os.MkdirAll(e.ConfigDir, 0o700); err != nil {
		t.Fatal(err)
	}
	e.writeProject(t, "allow: [example.com]\n")
	r = editRun(t, e, e.WorkDir, env, "--edit")
	if r.Code != 0 || r.Stdout != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q", r.Code, r.Stdout, r.Stderr)
	}
	if !strings.Contains(r.Stderr, "saved ") {
		t.Errorf("no saved line: %q", r.Stderr)
	}
	files, _ := filepath.Glob(filepath.Join(e.Home, ".config", "masen", "project-*.yaml"))
	if len(files) != 1 {
		t.Fatalf("want one project-*.yaml, found %v", files)
	}
	if !strings.Contains(r.Stderr, "saved "+files[0]) {
		t.Errorf("saved line does not name %s: %q", files[0], r.Stderr)
	}
	editPerm(t, files[0], 0o600)
	editEmpty(t, tmp)

	d := run(t, e, "true")
	if d.Code != 0 {
		t.Fatalf("run exit %d: %s", d.Code, d.Stderr)
	}
	if !strings.Contains(d.Stderr, "Project file: "+files[0]) {
		t.Errorf("summary does not show the project file: %s", d.Stderr)
	}
	found := false
	for _, l := range strings.Split(d.Stderr, "\n") {
		if strings.Contains(l, filepath.Join(e.Home, "data")) && regexp.MustCompile(`\bro\b`).MatchString(l) && strings.Contains(l, "top level") {
			found = true
		}
	}
	if !found {
		t.Errorf("no mount line for the saved mount: %s", d.Stderr)
	}
}

func TestEditInHomeRefused(t *testing.T) {
	e := newEnv(t)
	before := listing(t, e.Home)
	sd, tmp := t.TempDir(), t.TempDir()
	ed := editScript(t, sd, "exit 0")
	r := editRun(t, e, e.Home, []string{"EDITOR=" + ed, "TMPDIR=" + tmp}, "--edit")
	if r.Code != 125 || !strings.Contains(r.Stderr, "masen: does not run in "+e.Home+"; work in a directory below it") {
		t.Errorf("exit %d, stderr %q", r.Code, r.Stderr)
	}
	if _, err := os.Stat(filepath.Join(sd, "record")); err == nil {
		t.Error("an editor was started")
	}
	sameListing(t, e.Home, before)
	editEmpty(t, tmp)
}

func TestEditUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"--edit", "--mount", "x"},
		{"--edit", "true"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			e := newEnv(t)
			before := listing(t, e.Home)
			sd, tmp := t.TempDir(), t.TempDir()
			ed := editScript(t, sd, "exit 0")
			r := editRun(t, e, e.WorkDir, []string{"EDITOR=" + ed, "TMPDIR=" + tmp}, args...)
			if r.Code != 125 || !strings.Contains(r.Stderr, "masen: --edit takes no other option") {
				t.Errorf("exit %d, stderr %q", r.Code, r.Stderr)
			}
			if _, err := os.Stat(filepath.Join(sd, "record")); err == nil {
				t.Error("an editor was started")
			}
			sameListing(t, e.Home, before)
			editEmpty(t, tmp)
		})
	}
}

func TestEditFailingEditor(t *testing.T) {
	e := newEnv(t)
	e.writeProject(t, "")
	before := listing(t, e.Home)
	sd, tmp := t.TempDir(), t.TempDir()
	ed := editScript(t, sd, "exit 3")
	r := editRun(t, e, e.WorkDir, []string{"EDITOR=" + ed, "TMPDIR=" + tmp}, "--edit")
	if r.Code != 125 || !strings.Contains(r.Stderr, "masen: editor exited with status 3;") || !strings.Contains(r.Stderr, "not changed") {
		t.Errorf("exit %d, stderr %q", r.Code, r.Stderr)
	}
	sameListing(t, e.Home, before)
	editEmpty(t, tmp)
}

// editInSandbox runs masen --edit in a sandbox. The editor script and its
// record are in the working directory. withRO mounts the config directory ro.
func editInSandbox(t *testing.T, withRO bool) (e *testEnv, r result, before []string, outerBytes []byte) {
	t.Helper()
	e = newEnv(t)
	ed := editScript(t, e.WorkDir, "printf 'mounts:\\n  ~/data: ro\\n' > \"$last\"")
	outer := "env: [EDITOR]\n"
	if withRO {
		outer += "mounts:\n  ~/.config/masen: ro\n"
	}
	e.writeProject(t, outer)
	before = listing(t, e.ConfigDir)
	outerBytes, _ = os.ReadFile(e.projectPath())
	prog := `/run/masen/masen --edit; echo "inner=$?"; cat "$HOME/.config/masen/` + filepath.Base(e.projectPath()) + `" 2>/dev/null; true`
	r = editRun(t, e, e.WorkDir, []string{"EDITOR=" + ed}, "sh", "-c", prog)
	return
}

func editHostUnchanged(t *testing.T, e *testEnv, before []string, outerBytes []byte) {
	t.Helper()
	sameListing(t, e.ConfigDir, before)
	got, _ := os.ReadFile(e.projectPath())
	if !bytes.Equal(got, outerBytes) {
		t.Errorf("outer project file bytes changed: %q", got)
	}
}

func TestEditInSandboxReadOnlyProjectDir(t *testing.T) {
	e, r, before, ob := editInSandbox(t, true)
	if r.Code != 0 {
		t.Fatalf("outer exit %d, stderr %q", r.Code, r.Stderr)
	}
	if strings.Contains(r.Stdout, "inner=0") || !strings.Contains(r.Stdout, "inner=") {
		t.Errorf("inner edit should fail: stdout %q", r.Stdout)
	}
	if strings.Contains(r.Stderr, "saved ") {
		t.Errorf("inner edit saved: %q", r.Stderr)
	}
	if !strings.Contains(r.Stderr, "masen:") || !strings.Contains(r.Stderr, filepath.Base(e.projectPath())) {
		t.Errorf("stderr lacks the inner error: %q", r.Stderr)
	}
	editHostUnchanged(t, e, before, ob)
}

func TestEditInSandboxNoMount(t *testing.T) {
	e, r, before, ob := editInSandbox(t, false)
	if r.Code != 0 {
		t.Fatalf("outer exit %d, stderr %q", r.Code, r.Stderr)
	}
	if !strings.Contains(r.Stdout, "inner=125") || strings.Contains(r.Stdout, editYAML) {
		t.Errorf("stdout %q", r.Stdout)
	}
	if !strings.Contains(r.Stderr, "no project file for "+e.WorkDir+"; create one with masen --import SOURCE") || strings.Contains(r.Stderr, "saved ") {
		t.Errorf("stderr %q", r.Stderr)
	}
	editHostUnchanged(t, e, before, ob)
}

const editLockedMessage = ": the project file is locked, probably by another masen --edit. Fix: finish that session; if it is stopped, resume it with fg\n"

// editProc is a masen --edit that runs in the background in its own process group.
type editProc struct {
	cmd    *exec.Cmd
	stderr fileText // a file, so that a process that outlives masen cannot hold up Wait
	done   chan error
}

// fileText is the text of a file.
type fileText string

func (f fileText) String() string {
	b, _ := os.ReadFile(string(f))
	return string(b)
}

// startEdit starts masen --edit in the working directory. The test ends the
// process group when it ends.
func startEdit(t *testing.T, e *testEnv, env ...string) *editProc {
	t.Helper()
	errFile, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	defer errFile.Close()
	p := &editProc{stderr: fileText(errFile.Name()), done: make(chan error, 1)}
	p.cmd = exec.Command(masenBin, "--edit")
	p.cmd.Dir = e.WorkDir
	p.cmd.Env = append([]string{"HOME=" + e.Home, "PATH=" + os.Getenv("PATH"), "NO_COLOR=1"}, env...)
	p.cmd.Stderr = errFile
	p.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL) })
	go func() { p.done <- p.cmd.Wait() }()
	return p
}

// exited reports whether the process has ended. Once it has, code is its exit code.
func (p *editProc) exited() (code int, ok bool) {
	select {
	case err := <-p.done:
		p.done <- err
		if ee, isExit := err.(*exec.ExitError); isExit {
			return ee.ExitCode(), true
		}
		if err != nil {
			return -1, true
		}
		return 0, true
	default:
		return 0, false
	}
}

func (p *editProc) wait(t *testing.T) int {
	t.Helper()
	deadline := time.Now().Add(waitLimit)
	for {
		if code, ok := p.exited(); ok {
			return code
		}
		if time.Now().After(deadline) {
			t.Fatalf("masen --edit did not end; stderr %q", p.stderr.String())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// holdingEditor is an editor that writes its process id and its open files into
// dir, then creates dir/started and waits for dir/go.
func holdingEditor(t *testing.T, dir, text string) string {
	t.Helper()
	return editScript(t, dir, `printf '%s\n' "$$" > '`+dir+`/pid'
for l in /proc/$$/fd/*; do readlink "$l"; done > '`+dir+`/fds'
printf '`+text+`\n' >> "$last"
touch '`+dir+`/started'
while [ ! -e '`+dir+`/go' ]; do sleep 0.02; done`)
}

// secondEdit runs a second masen --edit with an editor that only records its start.
// It fails the test if the editor started.
func secondEdit(t *testing.T, e *testEnv) result {
	t.Helper()
	sd, tmp := t.TempDir(), t.TempDir()
	ed := editScript(t, sd, "exit 0")
	r := editRun(t, e, e.WorkDir, []string{"EDITOR=" + ed, "TMPDIR=" + tmp}, "--edit")
	if _, err := os.Stat(filepath.Join(sd, "record")); err == nil {
		t.Error("the editor of the second session started")
	}
	editEmpty(t, tmp)
	return r
}

// wantLocked checks that a second --edit is refused with the lock message.
func wantLocked(t *testing.T, e *testEnv) {
	t.Helper()
	r := secondEdit(t, e)
	if r.Code != 125 || r.Stdout != "" || r.Stderr != "masen: "+e.projectPath()+editLockedMessage {
		t.Errorf("second edit: exit %d, stdout %q, stderr %q", r.Code, r.Stdout, r.Stderr)
	}
}

// wantEditWorks checks that --edit saves a change.
func wantEditWorks(t *testing.T, e *testEnv, text string) {
	t.Helper()
	sd, tmp := t.TempDir(), t.TempDir()
	ed := editScript(t, sd, `printf '`+text+`\n' >> "$last"`)
	r := editRun(t, e, e.WorkDir, []string{"EDITOR=" + ed, "TMPDIR=" + tmp}, "--edit")
	if r.Code != 0 || !strings.Contains(r.Stderr, "saved "+e.projectPath()) {
		t.Fatalf("edit after the lock: exit %d, stderr %q", r.Code, r.Stderr)
	}
	if got, _ := os.ReadFile(e.projectPath()); !strings.Contains(string(got), text) {
		t.Errorf("project file lacks %q: %q", text, got)
	}
}

func TestEditSecondSessionRefused(t *testing.T) {
	e := newEnv(t)
	e.writeProject(t, "")
	sd, tmp := t.TempDir(), t.TempDir()
	first := startEdit(t, e, "EDITOR="+holdingEditor(t, sd, "# first"), "TMPDIR="+tmp)
	waitForFile(t, filepath.Join(sd, "started"))

	wantLocked(t, e)

	// A run, --inspect and an import of the locked directory take no lock.
	if r := run(t, e, "true"); r.Code != 0 {
		t.Errorf("run: exit %d, stderr %q", r.Code, r.Stderr)
	}
	if r := run(t, e, "--inspect"); r.Code != 0 {
		t.Errorf("--inspect: exit %d, stderr %q", r.Code, r.Stderr)
	}
	other := filepath.Join(e.Home, "other")
	if err := os.Mkdir(other, 0o700); err != nil {
		t.Fatal(err)
	}
	isd := t.TempDir()
	imp := editScript(t, isd, `printf '# imported\n' >> "$last"`)
	r := editRun(t, e, other, []string{"EDITOR=" + imp, "TMPDIR=" + t.TempDir()}, "--import", e.WorkDir)
	if r.Code != 0 || !strings.Contains(r.Stderr, "saved ") {
		t.Errorf("import: exit %d, stderr %q", r.Code, r.Stderr)
	}
	// The editor did not get the descriptor of the project file.
	fds, _ := os.ReadFile(filepath.Join(sd, "fds"))
	if strings.Contains(string(fds), filepath.Base(e.projectPath())) {
		t.Errorf("the editor has the project file open:\n%s", fds)
	}

	if err := os.WriteFile(filepath.Join(sd, "go"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if code := first.wait(t); code != 0 {
		t.Fatalf("first edit: exit %d, stderr %q", code, first.stderr.String())
	}
	wantEditWorks(t, e, "# after")
	if got, _ := os.ReadFile(e.projectPath()); !strings.Contains(string(got), "# first") {
		t.Errorf("the text of the first session is lost: %q", got)
	}
}

// The lock ends with the session, however the session ends.
func TestEditLockEndsWithSession(t *testing.T) {
	cases := []struct {
		name string
		end  func(t *testing.T, p *editProc, sd string)
		code int
	}{
		{"cancel", func(t *testing.T, p *editProc, sd string) {
			// Only the editor ends, by a signal.
			pid, _ := strconv.Atoi(strings.TrimSpace(readFile(t, filepath.Join(sd, "pid"))))
			syscall.Kill(pid, syscall.SIGKILL)
		}, 125},
		{"SIGTERM", func(t *testing.T, p *editProc, sd string) {
			syscall.Kill(p.cmd.Process.Pid, syscall.SIGTERM)
		}, 125},
		{"kill -9", func(t *testing.T, p *editProc, sd string) {
			syscall.Kill(p.cmd.Process.Pid, syscall.SIGKILL)
		}, -1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.writeProject(t, "")
			sd, tmp := t.TempDir(), t.TempDir()
			p := startEdit(t, e, "EDITOR="+holdingEditor(t, sd, "# lost"), "TMPDIR="+tmp)
			waitForFile(t, filepath.Join(sd, "started"))
			wantLocked(t, e)
			c.end(t, p, sd)
			if code := p.wait(t); code != c.code {
				t.Errorf("exit %d, want %d; stderr %q", code, c.code, p.stderr.String())
			}
			if c.name == "kill -9" {
				// The editor still runs after kill -9. It has no lock, and it
				// changes only its copy.
				pid, _ := strconv.Atoi(strings.TrimSpace(readFile(t, filepath.Join(sd, "pid"))))
				if syscall.Kill(pid, 0) != nil {
					t.Fatal("the editor ended with masen; the test needs a running editor")
				}
			}
			wantEditWorks(t, e, "# next")
			if got := readFile(t, e.projectPath()); strings.Contains(got, "# lost") {
				t.Errorf("an ended session saved its text: %q", got)
			}
		})
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestEditLockAfterEditorFailsAndNoChange(t *testing.T) {
	for name, body := range map[string]string{"failing editor": "exit 3", "no change": "true"} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.writeProject(t, "")
			sd, tmp := t.TempDir(), t.TempDir()
			ed := editScript(t, sd, body)
			editRun(t, e, e.WorkDir, []string{"EDITOR=" + ed, "TMPDIR=" + tmp}, "--edit")
			wantEditWorks(t, e, "# next")
		})
	}
}

func TestEditStoppedSessionKeepsLock(t *testing.T) {
	e := newEnv(t)
	e.writeProject(t, "")
	sd, tmp := t.TempDir(), t.TempDir()
	ed := holdingEditor(t, sd, "# stopped")
	s := startJobShell(t, e)
	s.send("EDITOR=" + ed + " TMPDIR=" + tmp + " " + masenBin + " --edit\n")
	waitForFile(t, filepath.Join(sd, "started"))
	s.send(ctrlZ)
	s.nextPrompt()
	s.waitStopped("masen", true)

	wantLocked(t, e)

	if err := os.WriteFile(filepath.Join(sd, "go"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s.send("fg\n")
	s.nextPrompt()
	s.until("the saved line", func() bool { return strings.Contains(s.out.String(), "saved "+e.projectPath()) })
	if got := readFile(t, e.projectPath()); !strings.Contains(got, "# stopped") {
		t.Errorf("fg did not complete the session: %q", got)
	}
	wantEditWorks(t, e, "# next")
}

// Two sessions that save at the same moment: the second is refused before its
// editor starts, so no saved text is lost. Many rounds.
func TestEditTwoSessionsSavingTogether(t *testing.T) {
	e := newEnv(t)
	e.writeProject(t, "")
	const rounds = 40
	for round := 0; round < rounds; round++ {
		sd, tmp := t.TempDir(), t.TempDir()
		type session struct {
			name string
			proc *editProc
		}
		all := []session{{name: "A"}, {name: "B"}}
		for i := range all {
			// Start the sessions in the other order in each second round.
			s := &all[i]
			if round%2 == 1 {
				s = &all[len(all)-1-i]
			}
			script := filepath.Join(sd, "editor-"+s.name+".sh")
			body := "#!/bin/sh\nfor last; do :; done\nprintf '# " + s.name + strconv.Itoa(round) + "\\n' >> \"$last\"\n" +
				"touch '" + filepath.Join(sd, "ready-"+s.name) + "'\n" +
				"while [ ! -e '" + filepath.Join(sd, "go") + "' ]; do sleep 0.01; done\n"
			if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
				t.Fatal(err)
			}
			s.proc = startEdit(t, e, "EDITOR="+script, "TMPDIR="+tmp)
		}
		waitSettled(t, sd, all[0].proc, all[1].proc)
		if err := os.WriteFile(filepath.Join(sd, "go"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		winners := 0
		for _, s := range all {
			code := s.proc.wait(t)
			ready := fileExists(filepath.Join(sd, "ready-"+s.name))
			switch {
			case code == 0:
				winners++
				if !ready {
					t.Errorf("round %d: %s saved without an editor", round, s.name)
				}
			case code == 125 && !ready && s.proc.stderr.String() == "masen: "+e.projectPath()+editLockedMessage:
			default:
				t.Fatalf("round %d: %s exit %d, editor started %v, stderr %q", round, s.name, code, ready, s.proc.stderr.String())
			}
		}
		final := readFile(t, e.projectPath())
		if winners != 1 {
			t.Fatalf("round %d: %d sessions saved, want 1", round, winners)
		}
		for _, s := range all {
			if code, _ := s.proc.exited(); code == 0 && !strings.Contains(final, "# "+s.name+strconv.Itoa(round)+"\n") {
				t.Fatalf("round %d: the saved text of %s is lost:\n%s", round, s.name, final)
			}
		}
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// waitSettled waits until both editors started, or one session ended. Then the
// test can let the editors go.
func waitSettled(t *testing.T, sd string, a, b *editProc) {
	t.Helper()
	deadline := time.Now().Add(waitLimit)
	for {
		_, aDone := a.exited()
		_, bDone := b.exited()
		if aDone || bDone || (fileExists(filepath.Join(sd, "ready-A")) && fileExists(filepath.Join(sd, "ready-B"))) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the sessions did not settle")
		}
		time.Sleep(2 * time.Millisecond)
	}
}
