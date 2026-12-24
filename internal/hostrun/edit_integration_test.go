//go:build integration

package hostrun

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/r4d01/masen/internal/project"
)

const (
	goodText = "allow:\n  - example.com\n"
	oldText  = "allow:\n  - old.example\n"
	badText  = "bogus: 1\n"
)

// editFixture is a temporary HOME and TMPDIR plus an editor script. No test
// here is parallel, because HOME, TMPDIR, VISUAL and EDITOR belong to the
// process.
type editFixture struct {
	t                    *testing.T
	home, proj, tmp, rec string
	projectPath          string
	sigch                chan<- os.Signal
	sigReady             chan struct{}

	// The injected stopNotify fills these fields: the number of calls, and the
	// masen-edit- entries in TMPDIR at its last call.
	stopCalls  int
	leftAtStop []string

	// When importSrc is set, exec runs --import with it. readSource reads the
	// source. The default fails the test.
	importSrc  string
	readSource func(string) ([]byte, error)
	// When save is set, it replaces project.Save.
	save func(string, project.Original, []byte) error
}

func (f *editFixture) exec(env editEnv) int {
	if f.importSrc != "" {
		return importWith(editConfig{Home: f.home, Start: f.proj, Cwd: f.proj}, f.importSrc, env)
	}
	return editWith(editConfig{Home: f.home, Start: f.proj, Cwd: f.proj}, env)
}

// envFor builds the editEnv with the stand-ins of the fixture.
func (f *editFixture) envFor(stdin, stdout, stderr *os.File, notify func(chan<- os.Signal, ...os.Signal)) editEnv {
	save := project.Save
	if f.save != nil {
		save = f.save
	}
	return editEnv{
		save:  save,
		stdin: stdin, stdout: stdout, stderr: stderr,
		getenv: os.Getenv, lookPath: lookPathOrFail,
		notify:     notify,
		stopNotify: f.editStopNotify,
		readSource: func(src string) ([]byte, error) {
			if f.readSource == nil {
				f.t.Errorf("readSource called for %q", src)
				return nil, errors.New("unexpected read")
			}
			return f.readSource(src)
		},
	}
}

func newEditFixture(t *testing.T) *editFixture {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &editFixture{t: t, home: filepath.Join(base, "home"), tmp: filepath.Join(base, "tmp"), rec: filepath.Join(base, "record")}
	f.proj = filepath.Join(f.home, "proj")
	for _, d := range []string{f.home, f.proj, f.tmp} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", f.home)
	t.Setenv("TMPDIR", f.tmp)
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "")
	f.projectPath = filepath.Join(f.home, ".config", "masen", project.FileName(f.proj))
	return f
}

// existing creates the project file p with the given text.
func (f *editFixture) existing(text string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(f.projectPath), 0o700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(f.projectPath, []byte(text), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

// editor writes a script that records its arguments, sets f to the path of
// the copy (its last argument) and then runs body. It returns the path of the
// script.
func (f *editFixture) editor(body string) string {
	f.t.Helper()
	p := filepath.Join(filepath.Dir(f.rec), "editor.sh")
	body = strings.ReplaceAll(body, "$PROJECT_FILE", f.projectPath)
	script := "#!/bin/sh\necho \"$@\" >> '" + f.rec + "'\nfor f; do :; done\n" + body + "\n"
	if err := os.WriteFile(p, []byte(script), 0o700); err != nil {
		f.t.Fatal(err)
	}
	return p
}

func (f *editFixture) calls() []string {
	b, _ := os.ReadFile(f.rec)
	s := strings.TrimSpace(string(b))
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func (f *editFixture) tmpEntries() []string {
	ents, err := os.ReadDir(f.tmp)
	if err != nil {
		f.t.Fatal(err)
	}
	var names []string
	for _, e := range ents {
		names = append(names, e.Name())
	}
	return names
}

func (f *editFixture) projectText() (string, bool) {
	b, err := os.ReadFile(f.projectPath)
	if err != nil {
		return "", false
	}
	return string(b), true
}

// run calls editWith for project file p. stdin and stderr are files. The injected
// notify records the channel, so that tests can send signals into it.
func (f *editFixture) run(stdin, stderr *os.File) int {
	f.sigReady = make(chan struct{})
	return f.exec(f.envFor(stdin, nil, stderr,
		func(c chan<- os.Signal, _ ...os.Signal) {
			f.sigch = c
			close(f.sigReady)
		}))
}

// editStopNotify records what is in TMPDIR when the signals are not caught
// again.
func (f *editFixture) editStopNotify(chan<- os.Signal) {
	f.stopCalls++
	f.leftAtStop = nil
	for _, n := range f.tmpEntries() {
		if strings.HasPrefix(n, "masen-edit-") {
			f.leftAtStop = append(f.leftAtStop, n)
		}
	}
}

// newProjectFixture is a fixture whose directory has the project file oldText.
func newProjectFixture(t *testing.T) *editFixture {
	f := newEditFixture(t)
	f.existing(oldText)
	return f
}

// wantOld checks that the project file still holds oldText.
func (f *editFixture) wantOld() {
	f.t.Helper()
	if got, _ := f.projectText(); got != oldText {
		f.t.Errorf("project file = %q, want it unchanged", got)
	}
}

func lookPathOrFail(name string) (string, error) {
	if strings.Contains(name, "/") {
		return name, nil
	}
	return exec.LookPath(name)
}

// simple runs an edit with answers as stdin (empty: end of input). It returns
// the exit code and everything that was written to stderr.
func (f *editFixture) simple(answers string) (int, string) {
	f.t.Helper()
	dir := f.t.TempDir()
	in, err := os.Create(filepath.Join(dir, "in"))
	if err != nil {
		f.t.Fatal(err)
	}
	in.WriteString(answers)
	in.Seek(0, 0)
	errf, err := os.Create(filepath.Join(dir, "err"))
	if err != nil {
		f.t.Fatal(err)
	}
	devnull, err := os.OpenFile("/dev/null", os.O_WRONLY, 0)
	if err != nil {
		f.t.Fatal(err)
	}
	defer devnull.Close()
	code := f.exec(f.envFor(in, devnull, errf,
		func(c chan<- os.Signal, _ ...os.Signal) { f.sigch = c }))
	b, _ := os.ReadFile(errf.Name())
	return code, string(b)
}

func (f *editFixture) use(script string) { f.t.Setenv("EDITOR", script) }

func wantCode(t *testing.T, got, want int, stderr string) {
	t.Helper()
	if got != want {
		t.Fatalf("exit = %d, want %d; stderr:\n%s", got, want, stderr)
	}
}

func wantIn(t *testing.T, s string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(s, p) {
			t.Errorf("output lacks %q:\n%s", p, s)
		}
	}
}

func TestEditExistingReplaced(t *testing.T) {
	f := newEditFixture(t)
	f.existing(badText) // an invalid project file can still be opened and fixed
	f.use(f.editor(`cat "$f" | grep -q bogus && printf '%s' 'allow:
  - example.com
' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 0, msg)
	if got, _ := f.projectText(); got != goodText {
		t.Errorf("project file = %q", got)
	}
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
}

func TestEditVisualBeatsEditor(t *testing.T) {
	f := newProjectFixture(t)
	good := f.editor(`printf '%s' 'allow:
  - example.com
' > "$f"`)
	f.t.Setenv("EDITOR", "/nonexistent/editor")
	f.t.Setenv("VISUAL", good)
	code, msg := f.simple("")
	wantCode(t, code, 0, msg)
}

func TestEditEditorArguments(t *testing.T) {
	f := newProjectFixture(t)
	f.t.Setenv("VISUAL", f.editor(`:`)+" --wait")
	code, msg := f.simple("")
	wantCode(t, code, 0, msg)
	c := f.calls()
	if len(c) != 1 || !strings.HasPrefix(c[0], "--wait ") || !strings.HasSuffix(c[0], "/"+filepath.Base(f.projectPath)) {
		t.Errorf("calls = %q", c)
	}
}

func TestEditMissingEditor(t *testing.T) {
	f := newProjectFixture(t)
	f.t.Setenv("EDITOR", "masen-no-such-editor")
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, `masen: editor "masen-no-such-editor" (from $EDITOR) not found: install it or set VISUAL or EDITOR`)
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
}

func TestEditEditorFailsSavesNothing(t *testing.T) {
	f := newProjectFixture(t)
	f.use(f.editor(`printf '%s' 'allow:
  - example.com
' > "$f"
exit 3`))
	code, msg := f.simple("y\n")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: editor exited with status 3; "+f.projectPath+" not changed")
	f.wantOld()
	if len(f.calls()) != 1 {
		t.Error("editor reopened after a failure")
	}
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
}

func TestEditEditorKilledBySignal(t *testing.T) {
	f := newProjectFixture(t)
	f.use(f.editor(`kill -KILL $$`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: editor exited with status 137; ")
}

// An invalid text is saved as it is. Masen reports the first error and exits
// with 125, and it asks no question.
func TestEditInvalidTextIsSaved(t *testing.T) {
	f := newProjectFixture(t)
	f.use(f.editor(`printf '%s' "$BAD" > "$f"`))
	t.Setenv("BAD", badText)
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	want := "masen: " + f.projectPath + ": "
	if !strings.HasPrefix(msg, want) || strings.Count(msg, "\n") != 1 || !strings.HasSuffix(msg, "; saved\n") {
		t.Errorf("stderr = %q, want one line starting %q ending \"; saved\"", msg, want)
	}
	if got, _ := f.projectText(); got != badText {
		t.Errorf("project file = %q, want the edited text", got)
	}
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
}

// --edit opens a project file whose content is not valid YAML.
func TestEditOpensInvalidYAML(t *testing.T) {
	f := newProjectFixture(t)
	f.existing("a: [\n")
	f.use(f.editor(`printf '%s' 'allow:
  - example.com
' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 0, msg)
	if got, _ := f.projectText(); got != goodText {
		t.Errorf("project file = %q", got)
	}
}

func TestEditSpecCheckRefusesText(t *testing.T) {
	f := newProjectFixture(t)
	f.use(f.editor(`printf '%s' 'mounts:
  /a: ro
  /a/: rw
' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: "+f.projectPath+": ")
	if got, _ := f.projectText(); !strings.Contains(got, "/a/: rw") {
		t.Errorf("project file = %q, want the edited text", got)
	}
}

// A text of more than 1 MiB is not saved. The kept copy holds it.
func TestEditOversizeNotSaved(t *testing.T) {
	f := newProjectFixture(t)
	f.use(f.editor(`head -c 1100000 /dev/zero | tr '\0' '#' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "larger than 1048576 bytes", "not saved, your text is in ")
	f.wantOld()
	kept := f.tmpEntries()
	if len(kept) != 1 {
		t.Fatalf("TMPDIR = %v, want the kept directory", kept)
	}
	wantIn(t, msg, filepath.Join(f.tmp, kept[0], filepath.Base(f.projectPath)))
}

func TestEditCopyReplacedByNonFile(t *testing.T) {
	f := newProjectFixture(t)
	f.use(f.editor(`rm "$f"; ln -s /etc/passwd "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "not a regular file", f.projectPath+" not changed")
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
}

// An editor that leaves the copy unreadable does not lose the text. Masen
// keeps the copy and names it.
func TestEditUnreadableCopyIsKept(t *testing.T) {
	skipAsRoot(t)
	f := newProjectFixture(t)
	f.use(f.editor(`printf '%s' 'allow: [new.example]
' > "$f"; chmod 000 "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	f.wantOld()
	draft := restoreKeptDraft(t, f)
	wantIn(t, msg, "masen: cannot read the editing copy: open "+draft+": permission denied; not saved, your text is in "+draft+"\n")
	wantKeptDraft(t, f, msg, "allow: [new.example]\n")
}

func skipAsRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root ignores file permissions")
	}
}

// restoreKeptDraft gives the read permission back, as the user does. It
// returns the path of the draft.
func restoreKeptDraft(t *testing.T, f *editFixture) (draft string) {
	t.Helper()
	dirs := f.tmpEntries()
	if len(dirs) != 1 {
		t.Fatalf("expected one recovery directory, got %v", dirs)
	}
	draft = filepath.Join(f.tmp, dirs[0], filepath.Base(f.projectPath))
	if err := os.Chmod(draft, 0o600); err != nil {
		t.Fatal(err)
	}
	return draft
}

func TestEditRefusedProjectNeverStartsEditor(t *testing.T) {
	f := newEditFixture(t)
	f.existing(goodText)
	if err := os.Chmod(f.projectPath, 0o664); err != nil {
		t.Fatal(err)
	}
	f.use(f.editor(`:`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, f.projectPath, "Fix:")
	if len(f.calls()) != 0 {
		t.Error("the editor started")
	}
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
}

func TestEditConflictKeepsCopy(t *testing.T) {
	f := newProjectFixture(t)
	f.use(f.editor(`umask 077
printf '%s' 'allow:
  - mine.example
' > "$f"
printf '%s' 'allow:
  - theirs.example
' > "$PROJECT_FILE.new" && mv "$PROJECT_FILE.new" "$PROJECT_FILE"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	ents := f.tmpEntries()
	if len(ents) != 1 {
		t.Fatalf("TMPDIR = %v; stderr %q", ents, msg)
	}
	copyPath := filepath.Join(f.tmp, ents[0], filepath.Base(f.projectPath))
	wantIn(t, msg, "masen: "+f.projectPath+" changed while you were editing; your text is in "+copyPath)
	if b, _ := os.ReadFile(copyPath); string(b) != "allow:\n  - mine.example\n" {
		t.Errorf("copy = %q", b)
	}
	if got, _ := f.projectText(); got != "allow:\n  - theirs.example\n" {
		t.Errorf("project file = %q", got)
	}
}

// waitFor polls until cond is true or the deadline passes.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestEditSigtermWhileEditorRuns(t *testing.T) {
	f := newProjectFixture(t)
	ready := filepath.Join(f.tmp, "..", "ready")
	f.use(f.editor(`printf '%s' 'allow:
  - example.com
' > "$f"
touch '` + ready + `'
exec sleep 30`))
	dir := t.TempDir()
	errf, _ := os.Create(filepath.Join(dir, "err"))
	in, _ := os.Open("/dev/null")
	defer in.Close()
	codeCh := make(chan int, 1)
	go func() { codeCh <- f.run(in, errf) }()
	waitFor(t, "the editor", func() bool { _, err := os.Stat(ready); return err == nil })
	<-f.sigReady
	f.sigch <- syscall.SIGINT // dropped while the editor runs
	f.sigch <- syscall.SIGTERM
	select {
	case code := <-codeCh:
		b, _ := os.ReadFile(errf.Name())
		wantCode(t, code, 125, string(b))
		wantIn(t, string(b), "masen: received SIGTERM; "+f.projectPath+" not changed")
	case <-time.After(5 * time.Second):
		t.Fatal("editWith did not return after SIGTERM")
	}
	f.wantOld()
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
}

func TestEditSigintWhileEditorRunsIsDropped(t *testing.T) {
	f := newProjectFixture(t)
	ready := filepath.Join(f.tmp, "..", "ready")
	f.use(f.editor(`touch '` + ready + `'
i=0; while [ ! -e '` + ready + `.go' ] && [ $i -lt 500 ]; do sleep 0.01; i=$((i+1)); done
printf '%s' 'allow:
  - example.com
' > "$f"`))
	dir := t.TempDir()
	errf, _ := os.Create(filepath.Join(dir, "err"))
	in, _ := os.Open("/dev/null")
	defer in.Close()
	codeCh := make(chan int, 1)
	go func() { codeCh <- f.run(in, errf) }()
	waitFor(t, "the editor", func() bool { _, err := os.Stat(ready); return err == nil })
	<-f.sigReady
	f.sigch <- syscall.SIGINT
	f.sigch <- syscall.SIGQUIT
	os.WriteFile(ready+".go", nil, 0o600)
	select {
	case code := <-codeCh:
		b, _ := os.ReadFile(errf.Name())
		wantCode(t, code, 0, string(b))
	case <-time.After(10 * time.Second):
		t.Fatal("editWith did not return")
	}
	if got, _ := f.projectText(); got != goodText {
		t.Errorf("project file = %q", got)
	}
}

// signalAtPrompt runs editWith with pipes as stdin and stderr, sends sig one
// time after the prompt is printed, and returns the exit code and everything
// that was printed. Stdin stays open until editWith returns.
func (f *editFixture) signalAtPrompt(prompt string, sig os.Signal) (int, string) {
	f.t.Helper()
	inR, inW, _ := os.Pipe()
	errR, errW, _ := os.Pipe()
	defer inR.Close()
	defer inW.Close()
	defer errR.Close()
	codeCh := make(chan int, 1)
	go func() { codeCh <- f.run(inR, errW) }()

	var seen strings.Builder
	buf := make([]byte, 4096)
	for !strings.Contains(seen.String(), prompt) {
		errR.SetReadDeadline(time.Now().Add(10 * time.Second))
		n, err := errR.Read(buf)
		seen.Write(buf[:n])
		if err != nil {
			f.t.Fatalf("no prompt: %v\n%s", err, seen.String())
		}
	}
	<-f.sigReady
	f.sigch <- sig
	select {
	case code := <-codeCh:
		errW.Close()
		rest, _ := io.ReadAll(errR)
		seen.Write(rest)
		return code, seen.String()
	case <-time.After(5 * time.Second):
		f.t.Fatal("editWith did not return at the prompt")
		return 0, ""
	}
}

// editWantStopOrder checks that stopNotify ran one time, after the editing
// directory was removed (or while the directory was kept, for the conflict).
func (f *editFixture) editWantStopOrder(keptDir bool) {
	f.t.Helper()
	if f.stopCalls != 1 {
		f.t.Fatalf("stopNotify called %d times, want 1", f.stopCalls)
	}
	if keptDir && len(f.leftAtStop) != 1 || !keptDir && len(f.leftAtStop) != 0 {
		f.t.Errorf("masen-edit- directories at stopNotify = %v, keptDir = %v", f.leftAtStop, keptDir)
	}
}

// The signals stay caught until the editing directory is removed.
func TestEditSignalsCaughtUntilDirRemoved(t *testing.T) {
	cases := []struct {
		name   string
		editor string
		code   int
		kept   bool
	}{
		{"saved", `printf '%s' 'allow:
  - example.com
' > "$f"`, 0, false},
		{"no changes", `:`, 0, false},
		{"editor fails", `exit 3`, 125, false},
		{"conflict", `umask 077
printf '%s' 'allow:
  - mine.example
' > "$f"
printf '%s' 'allow:
  - theirs.example
' > "$PROJECT_FILE.new" && mv "$PROJECT_FILE.new" "$PROJECT_FILE"`, 125, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newProjectFixture(t)
			f.use(f.editor(c.editor))
			code, msg := f.simple("")
			wantCode(t, code, c.code, msg)
			f.editWantStopOrder(c.kept)
		})
	}
}

func TestEditSignalsCaughtUntilDirRemovedOnSigterm(t *testing.T) {
	f := newProjectFixture(t)
	ready := filepath.Join(f.tmp, "..", "ready")
	f.use(f.editor(`touch '` + ready + `'
exec sleep 30`))
	errf, _ := os.Create(filepath.Join(t.TempDir(), "err"))
	in, _ := os.Open("/dev/null")
	defer in.Close()
	codeCh := make(chan int, 1)
	go func() { codeCh <- f.run(in, errf) }()
	waitFor(t, "the editor", func() bool { _, err := os.Stat(ready); return err == nil })
	<-f.sigReady
	f.sigch <- syscall.SIGTERM
	select {
	case code := <-codeCh:
		wantCode(t, code, 125, "")
	case <-time.After(5 * time.Second):
		t.Fatal("editWith did not return after SIGTERM")
	}
	f.editWantStopOrder(false)
}

func (f *editFixture) wantNothingCreatedTmp() {
	f.t.Helper()
	if n := f.tmpEntries(); len(n) != 0 {
		f.t.Errorf("TMPDIR not empty: %v", n)
	}
}

func TestEditDevEntriesSaved(t *testing.T) {
	f := newProjectFixture(t)
	f.use(f.editor(`printf 'mounts:\n  /dev/ttyACM0: dev\n  ~/x: dev\n' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 0, msg)
	wantIn(t, msg, "saved "+f.projectPath)
	if got, _ := f.projectText(); !strings.Contains(got, "/dev/ttyACM0: dev") {
		t.Errorf("project file = %q", got)
	}
}

func TestEditDevOnSandboxNodeRefused(t *testing.T) {
	f := newProjectFixture(t)
	f.use(f.editor(`printf 'mounts:\n  /dev/null: dev\n' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "/dev/null")
}

func TestEditWithoutProject(t *testing.T) {
	f := newEditFixture(t)
	f.use(f.editor(`:`))
	code, msg := f.simple("y\n")
	wantCode(t, code, 125, msg)
	if msg != "masen: no project file for "+f.proj+"; create one with masen --import SOURCE\n" {
		t.Errorf("stderr = %q", msg)
	}
	if len(f.calls()) != 0 || f.stopCalls != 0 {
		t.Errorf("editor %q, stop %d", f.calls(), f.stopCalls)
	}
	f.wantNothingCreatedTmp()
	if _, err := os.Stat(filepath.Join(f.home, ".config")); err == nil {
		t.Error("the home directory got a .config")
	}
}

func TestEditUnchangedSavesNothing(t *testing.T) {
	f := newEditFixture(t)
	f.existing(goodText)
	f.use(f.editor(`:`))
	code, msg := f.simple("")
	wantCode(t, code, 0, msg)
	wantIn(t, msg, "masen: no changes, "+f.projectPath+" not saved")
	if got, _ := f.projectText(); got != goodText {
		t.Errorf("project file = %q", got)
	}
	f.wantNothingCreatedTmp()
}

// A relative entry and the absolute path of the same directory are duplicates at
// save, and also at the next run.
func TestEditRelativeAndAbsoluteDuplicate(t *testing.T) {
	f := newProjectFixture(t)
	f.use(f.editor(`printf '%s' 'mounts:
  x: ro
  '"$PROJ"'/x: rw
' > "$f"`))
	t.Setenv("PROJ", f.proj)
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	want := `masen: ` + f.projectPath + `: mount "x" (top level, ro) and "` + f.proj + `/x" (top level, rw) both resolve to ` + f.proj + `/x with different modes; use one mode; saved` + "\n"
	if msg != want {
		t.Errorf("stderr = %q, want %q", msg, want)
	}
	if got, _ := f.projectText(); !strings.Contains(got, "/x: rw") {
		t.Errorf("project file = %q, want the edited text", got)
	}
}

// An invalid value in a profile is reported on save, with the name of the
// profile and also if no entrypoint uses it.
func TestEditReportsInvalidProfile(t *testing.T) {
	for _, use := range []string{"", "    use: [spare]\n"} {
		f := newProjectFixture(t)
		f.use(f.editor(`printf '%s' "$BAD" > "$f"`))
		t.Setenv("BAD", "profiles:\n  - name: spare\n    env: [HOME]\nentrypoints:\n  - name: go\n    command: ['true']\n"+use)
		code, msg := f.simple("")
		wantCode(t, code, 125, msg)
		want := "masen: " + f.projectPath + ": profile spare: env name \"HOME\" is set by masen itself and can't be listed in the project file; saved\n"
		if msg != want {
			t.Errorf("use %q: stderr = %q, want %q", use, msg, want)
		}
	}
}

// A null item in a grant list is saved and reported.
func TestEditReportsNullItem(t *testing.T) {
	f := newProjectFixture(t)
	f.use(f.editor(`printf '%s' "$BAD" > "$f"`))
	t.Setenv("BAD", "env: [NULL, READY]\n")
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	line := "masen: " + f.projectPath + ": line 1: null item in a grant list. Remove the item or quote the name"
	if msg != line+"; saved\n" {
		t.Errorf("stderr = %q", msg)
	}
}

// An rw entry that contains the config directory is saved and reported.
func TestEditRWOverlapsProjectDir(t *testing.T) {
	f := newProjectFixture(t)
	f.use(f.editor(`printf '%s' 'mounts:
  ~/.config: rw
' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: "+f.projectPath+": ", "overlaps the config directory", "; saved")
	if got, _ := f.projectText(); !strings.Contains(got, "~/.config: rw") {
		t.Errorf("project file = %q, want the edited text", got)
	}
}

// Save reports the same first error as the next run.
func TestEditReportsFirstProjectError(t *testing.T) {
	f := newProjectFixture(t)
	f.use(f.editor(`printf '%s' "$BAD" > "$f"`))
	t.Setenv("BAD", twoErrors)
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, twoErrorsFirst)
	if strings.Contains(msg, "both resolve") {
		t.Errorf("save reported the duplicate first: %q", msg)
	}
}

// failAfterSaving saves for real, then reports that it could not sync the
// directory.
func (f *editFixture) failAfterSaving() {
	f.save = func(home string, orig project.Original, data []byte) error {
		if err := project.Save(home, orig, data); err != nil {
			return err
		}
		return &project.SyncError{Dir: filepath.Dir(f.projectPath), Err: errors.New("sync failed")}
	}
}

func TestEditSyncErrorAfterSave(t *testing.T) {
	f := newProjectFixture(t)
	f.failAfterSaving()
	f.use(f.editor(`printf '%s' "$GOOD" > "$f"`))
	t.Setenv("GOOD", goodText)
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	want := "masen: " + filepath.Dir(f.projectPath) + ": sync failed; " + f.projectPath + " saved, but may not survive a crash\n"
	if msg != want {
		t.Errorf("stderr = %q, want %q", msg, want)
	}
	if got, _ := f.projectText(); got != goodText {
		t.Errorf("project file = %q, want the edited text", got)
	}
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
}

func TestEditSyncErrorAndInvalidText(t *testing.T) {
	f := newProjectFixture(t)
	f.failAfterSaving()
	f.use(f.editor(`printf '%s' "$BAD" > "$f"`))
	t.Setenv("BAD", badText)
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	lines := strings.SplitAfter(msg, "\n")
	wantSync := "masen: " + filepath.Dir(f.projectPath) + ": sync failed; " + f.projectPath + " saved, but may not survive a crash\n"
	wantCheck := "masen: " + f.projectPath + `: line 1: unknown project file field "bogus"; saved` + "\n"
	if len(lines) != 3 || lines[0] != wantSync || lines[1] != wantCheck || lines[2] != "" {
		t.Errorf("stderr = %q, want %q then %q", msg, wantSync, wantCheck)
	}
	if got, _ := f.projectText(); got != badText {
		t.Errorf("project file = %q, want the edited text", got)
	}
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
}

// manual/import-edit.md quotes the message for a project file that is in place
// after a failed directory sync.
func TestManualQuotesSyncError(t *testing.T) {
	b, err := os.ReadFile("../../manual/import-edit.md")
	if err != nil {
		t.Fatal(err)
	}
	const want = "masen: /home/you/.config/masen: input/output error; /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml saved, but may not survive a crash\n"
	if !strings.Contains(string(b), want) {
		t.Errorf("manual/import-edit.md does not quote %q", want)
	}
}

// manual/import-edit.md quotes the message for a failed save.
func TestManualQuotesSaveError(t *testing.T) {
	b, err := os.ReadFile("../../manual/import-edit.md")
	if err != nil {
		t.Fatal(err)
	}
	const want = "masen: disk full; not saved, your text is in /tmp/masen-edit-1234567890/project-0123456789abcdef0123456789abcdef.yaml\n"
	if !strings.Contains(string(b), want) {
		t.Errorf("manual/import-edit.md does not quote %q", want)
	}
	if strings.Contains(string(b), "never lost") {
		t.Error("manual/import-edit.md promises that text is never lost")
	}
}

func TestEditSaveErrorKeepsDraft(t *testing.T) {
	f := newProjectFixture(t)
	f.use(f.editor(`printf 'allow: [new.example]\n' > "$f"`))
	f.save = func(string, project.Original, []byte) error { return errors.New("disk full") }
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	f.wantOld()
	wantKeptDraft(t, f, msg, "allow: [new.example]\n")
}

func TestEditOversizedKeepsWholeDraft(t *testing.T) {
	f := newProjectFixture(t)
	f.use(f.editor(`head -c 1100000 /dev/zero | tr '\0' '#' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	f.wantOld()
	wantKeptDraft(t, f, msg, strings.Repeat("#", 1100000))
}

// wantKeptDraft checks that one editing directory stays, that msg gives the path
// of its file and that the file holds want.
func wantKeptDraft(t *testing.T, f *editFixture, msg, want string) {
	t.Helper()
	dirs := f.tmpEntries()
	if len(dirs) != 1 {
		t.Fatalf("expected one recovery directory, got %v", dirs)
	}
	path := filepath.Join(f.tmp, dirs[0], filepath.Base(f.projectPath))
	wantIn(t, msg, "not saved, your text is in "+path)
	data, err := os.ReadFile(path)
	if err != nil || string(data) != want {
		t.Fatalf("draft has %d bytes, read error = %v", len(data), err)
	}
}

const lockedProject = ": the project file is locked, probably by another masen --edit. Fix: finish that session; if it is stopped, resume it with fg"

// startBlockedEdit starts an edit whose editor waits for the file "go" in the
// directory of the record. The editor gives up after 10 seconds, so that a
// second editor that starts by mistake cannot block the test. It returns the file
// to create, and a function that waits for the end of the edit and returns its
// exit code.
func (f *editFixture) startBlockedEdit() (release string, wait func() int) {
	f.t.Helper()
	base := filepath.Dir(f.rec)
	started, release := filepath.Join(base, "started"), filepath.Join(base, "go")
	f.use(f.editor(`printf '%s' 'allow:
  - first.example
' > "$f"
touch '` + started + `'
n=0
while [ ! -e '` + release + `' ] && [ $n -lt 500 ]; do sleep 0.02; n=$((n+1)); done`))
	errf, err := os.Create(filepath.Join(f.t.TempDir(), "err"))
	if err != nil {
		f.t.Fatal(err)
	}
	in, err := os.Open("/dev/null")
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { in.Close() })
	code := make(chan int, 1)
	go func() { code <- f.run(in, errf) }()
	waitFor(f.t, "the editor", func() bool { _, err := os.Stat(started); return err == nil })
	return release, func() int {
		select {
		case c := <-code:
			return c
		case <-time.After(10 * time.Second):
			f.t.Fatal("the first edit did not end")
			return 0
		}
	}
}

// secondEdit runs another edit of the same directory and returns its exit code
// and stderr. It shares no state with the first edit.
func (f *editFixture) secondEdit() (int, string) {
	f.t.Helper()
	errf, err := os.Create(filepath.Join(f.t.TempDir(), "err"))
	if err != nil {
		f.t.Fatal(err)
	}
	defer errf.Close()
	in, err := os.Open("/dev/null")
	if err != nil {
		f.t.Fatal(err)
	}
	defer in.Close()
	env := f.envFor(in, nil, errf, func(chan<- os.Signal, ...os.Signal) {})
	env.stopNotify = func(chan<- os.Signal) {}
	code := editWith(editConfig{Home: f.home, Start: f.proj, Cwd: f.proj}, env)
	b, _ := os.ReadFile(errf.Name())
	return code, string(b)
}

func TestEditSecondSessionRefusedBeforeEditor(t *testing.T) {
	f := newProjectFixture(t)
	release, wait := f.startBlockedEdit()
	// The first session must keep its lock when the garbage collector runs.
	for range 10 {
		runtime.GC()
		time.Sleep(time.Millisecond)
	}
	code, msg := f.secondEdit()
	if code != 125 || msg != "masen: "+f.projectPath+lockedProject+"\n" {
		t.Errorf("second edit: exit %d, stderr %q", code, msg)
	}
	if n := len(f.calls()); n != 1 {
		t.Errorf("%d editors started, want 1: %v", n, f.calls())
	}
	if n := f.tmpEntries(); len(n) != 1 {
		t.Errorf("the refused session made an editing directory: %v", n)
	}
	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if c := wait(); c != 0 {
		t.Fatalf("first edit exit %d", c)
	}
	if got, _ := f.projectText(); got != "allow:\n  - first.example\n" {
		t.Errorf("project file = %q", got)
	}
}

// Every way out of a session releases the lock.
func TestEditReleasesLockOnEveryReturnPath(t *testing.T) {
	cases := map[string]string{
		"no change":      `true`,
		"editor failure": `exit 3`,
		"saved":          "printf 'allow:\\n  - x.example\\n' > \"$f\"",
		"invalid text":   "printf 'bogus: 1\\n' > \"$f\"",
		"oversize":       `head -c 1100000 /dev/zero | tr '\0' '#' > "$f"`,
		"conflict": "umask 077\nprintf 'allow:\\n  - mine.example\\n' > \"$f\"\n" +
			"printf 'allow:\\n  - theirs.example\\n' > \"$PROJECT_FILE.new\" && mv \"$PROJECT_FILE.new\" \"$PROJECT_FILE\"",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			f := newProjectFixture(t)
			f.use(f.editor(body))
			f.simple("")
			f.wantUnlocked()
		})
	}
	t.Run("editor not found", func(t *testing.T) {
		f := newProjectFixture(t)
		f.use("masen-no-such-editor")
		code, msg := f.simple("")
		wantCode(t, code, 125, msg)
		f.wantUnlocked()
	})
}

// wantUnlocked checks that a new session can lock the project file.
func (f *editFixture) wantUnlocked() {
	f.t.Helper()
	o, err := project.LockForEdit(f.home, f.proj)
	if err != nil {
		f.t.Fatalf("the project file is still locked: %v", err)
	}
	o.Unlock()
}

// An import from a directory whose project file is locked works: --import takes no
// lock and does not look at the lock.
func TestImportFromLockedDirIgnoresLock(t *testing.T) {
	f, other := newDirFixture(t, "allow:\n  - example.com\n", 0o600)
	held, err := project.LockForEdit(f.home, other)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Unlock()
	f.use(f.editor(`:`))
	code, msg := f.simple("y\n")
	wantCode(t, code, 0, msg)
	if got, _ := f.projectText(); !strings.Contains(got, "example.com") {
		t.Errorf("project file = %q", got)
	}
	if _, err := project.LockForEdit(f.home, other); err == nil {
		t.Error("the import released the lock of the other session")
	}
}
