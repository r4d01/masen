//go:build integration

package hostrun

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/r4d01/masen/internal/profile"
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
	profilePath          string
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
	// When save is set, it replaces profile.Save.
	save func(string, profile.Original, []byte) error
}

func (f *editFixture) exec(env editEnv) int {
	if f.importSrc != "" {
		return importWith(editConfig{Home: f.home, Cwd: f.proj}, f.importSrc, env)
	}
	return editWith(editConfig{Home: f.home, Cwd: f.proj}, env)
}

// envFor builds the editEnv with the stand-ins of the fixture.
func (f *editFixture) envFor(stdin, stdout, stderr *os.File, notify func(chan<- os.Signal, ...os.Signal)) editEnv {
	save := profile.Save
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
	f.profilePath = filepath.Join(f.home, ".config", "masen", profile.FileName(f.proj))
	return f
}

// existing creates the profile p with the given text.
func (f *editFixture) existing(text string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(f.profilePath), 0o700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(f.profilePath, []byte(text), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

// editor writes a script that records its arguments, sets f to the path of
// the copy (its last argument) and then runs body. It returns the path of the
// script.
func (f *editFixture) editor(body string) string {
	f.t.Helper()
	p := filepath.Join(filepath.Dir(f.rec), "editor.sh")
	body = strings.ReplaceAll(body, "$PROFILE", f.profilePath)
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

func (f *editFixture) profileText() (string, bool) {
	b, err := os.ReadFile(f.profilePath)
	if err != nil {
		return "", false
	}
	return string(b), true
}

// run calls editWith for profile p. stdin and stderr are files. The injected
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

// newProfileFixture is a fixture whose folder has the profile oldText.
func newProfileFixture(t *testing.T) *editFixture {
	f := newEditFixture(t)
	f.existing(oldText)
	return f
}

// wantOld checks that the profile still holds oldText.
func (f *editFixture) wantOld() {
	f.t.Helper()
	if got, _ := f.profileText(); got != oldText {
		f.t.Errorf("profile = %q, want it unchanged", got)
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
	f.existing(badText) // an invalid profile can still be opened and fixed
	f.use(f.editor(`cat "$f" | grep -q bogus && printf '%s' 'allow:
  - example.com
' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 0, msg)
	if got, _ := f.profileText(); got != goodText {
		t.Errorf("profile = %q", got)
	}
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
}

func TestEditVisualBeatsEditor(t *testing.T) {
	f := newProfileFixture(t)
	good := f.editor(`printf '%s' 'allow:
  - example.com
' > "$f"`)
	f.t.Setenv("EDITOR", "/nonexistent/editor")
	f.t.Setenv("VISUAL", good)
	code, msg := f.simple("")
	wantCode(t, code, 0, msg)
}

func TestEditEditorArguments(t *testing.T) {
	f := newProfileFixture(t)
	f.t.Setenv("VISUAL", f.editor(`:`)+" --wait")
	code, msg := f.simple("")
	wantCode(t, code, 0, msg)
	c := f.calls()
	if len(c) != 1 || !strings.HasPrefix(c[0], "--wait ") || !strings.HasSuffix(c[0], "/"+filepath.Base(f.profilePath)) {
		t.Errorf("calls = %q", c)
	}
}

func TestEditMissingEditor(t *testing.T) {
	f := newProfileFixture(t)
	f.t.Setenv("EDITOR", "masen-no-such-editor")
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, `masen: editor "masen-no-such-editor" (from $EDITOR) not found: install it or set VISUAL or EDITOR`)
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
}

func TestEditEditorFailsSavesNothing(t *testing.T) {
	f := newProfileFixture(t)
	f.use(f.editor(`printf '%s' 'allow:
  - example.com
' > "$f"
exit 3`))
	code, msg := f.simple("y\n")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: editor exited with status 3; "+f.profilePath+" not changed")
	f.wantOld()
	if len(f.calls()) != 1 {
		t.Error("editor reopened after a failure")
	}
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
}

func TestEditEditorKilledBySignal(t *testing.T) {
	f := newProfileFixture(t)
	f.use(f.editor(`kill -KILL $$`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: editor exited with status 137; ")
}

// An invalid text is saved as it is. Masen reports the first error and exits
// with 125, and it asks no question.
func TestEditInvalidTextIsSaved(t *testing.T) {
	f := newProfileFixture(t)
	f.use(f.editor(`printf '%s' "$BAD" > "$f"`))
	t.Setenv("BAD", badText)
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	want := "masen: " + f.profilePath + ": "
	if !strings.HasPrefix(msg, want) || strings.Count(msg, "\n") != 1 || !strings.HasSuffix(msg, "; saved\n") {
		t.Errorf("stderr = %q, want one line starting %q ending \"; saved\"", msg, want)
	}
	if got, _ := f.profileText(); got != badText {
		t.Errorf("profile = %q, want the edited text", got)
	}
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
}

// --edit opens a profile whose content is not valid YAML.
func TestEditOpensInvalidYAML(t *testing.T) {
	f := newProfileFixture(t)
	f.existing("a: [\n")
	f.use(f.editor(`printf '%s' 'allow:
  - example.com
' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 0, msg)
	if got, _ := f.profileText(); got != goodText {
		t.Errorf("profile = %q", got)
	}
}

func TestEditSpecCheckRefusesText(t *testing.T) {
	f := newProfileFixture(t)
	f.use(f.editor(`printf '%s' 'mounts:
  /a: ro
  /a/: rw
' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: "+f.profilePath+": ")
	if got, _ := f.profileText(); !strings.Contains(got, "/a/: rw") {
		t.Errorf("profile = %q, want the edited text", got)
	}
}

// A text of more than 1 MiB is not saved. The kept copy holds it.
func TestEditOversizeNotSaved(t *testing.T) {
	f := newProfileFixture(t)
	f.use(f.editor(`head -c 1100000 /dev/zero | tr '\0' '#' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "larger than 1048576 bytes", "not saved, your text is in ")
	f.wantOld()
	kept := f.tmpEntries()
	if len(kept) != 1 {
		t.Fatalf("TMPDIR = %v, want the kept folder", kept)
	}
	wantIn(t, msg, filepath.Join(f.tmp, kept[0], filepath.Base(f.profilePath)))
}

func TestEditCopyReplacedByNonFile(t *testing.T) {
	f := newProfileFixture(t)
	f.use(f.editor(`rm "$f"; ln -s /etc/passwd "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "not a regular file", f.profilePath+" not changed")
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
}

func TestEditRefusedProfileNeverStartsEditor(t *testing.T) {
	f := newEditFixture(t)
	f.existing(goodText)
	if err := os.Chmod(f.profilePath, 0o664); err != nil {
		t.Fatal(err)
	}
	f.use(f.editor(`:`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, f.profilePath, "Fix:")
	if len(f.calls()) != 0 {
		t.Error("the editor started")
	}
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
}

func TestEditConflictKeepsCopy(t *testing.T) {
	f := newProfileFixture(t)
	f.use(f.editor(`umask 077
printf '%s' 'allow:
  - mine.example
' > "$f"
printf '%s' 'allow:
  - theirs.example
' > "$PROFILE.new" && mv "$PROFILE.new" "$PROFILE"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	ents := f.tmpEntries()
	if len(ents) != 1 {
		t.Fatalf("TMPDIR = %v; stderr %q", ents, msg)
	}
	copyPath := filepath.Join(f.tmp, ents[0], filepath.Base(f.profilePath))
	wantIn(t, msg, "masen: "+f.profilePath+" changed while you were editing; your text is in "+copyPath)
	if b, _ := os.ReadFile(copyPath); string(b) != "allow:\n  - mine.example\n" {
		t.Errorf("copy = %q", b)
	}
	if got, _ := f.profileText(); got != "allow:\n  - theirs.example\n" {
		t.Errorf("profile = %q", got)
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
	f := newProfileFixture(t)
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
		wantIn(t, string(b), "masen: received SIGTERM; "+f.profilePath+" not changed")
	case <-time.After(5 * time.Second):
		t.Fatal("editWith did not return after SIGTERM")
	}
	f.wantOld()
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
}

func TestEditSigintWhileEditorRunsIsDropped(t *testing.T) {
	f := newProfileFixture(t)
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
	if got, _ := f.profileText(); got != goodText {
		t.Errorf("profile = %q", got)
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
// folder was removed (or while the folder was kept, for the conflict).
func (f *editFixture) editWantStopOrder(keptFolder bool) {
	f.t.Helper()
	if f.stopCalls != 1 {
		f.t.Fatalf("stopNotify called %d times, want 1", f.stopCalls)
	}
	if keptFolder && len(f.leftAtStop) != 1 || !keptFolder && len(f.leftAtStop) != 0 {
		f.t.Errorf("masen-edit- folders at stopNotify = %v, keptFolder = %v", f.leftAtStop, keptFolder)
	}
}

// The signals stay caught until the editing folder is removed.
func TestEditSignalsCaughtUntilFolderRemoved(t *testing.T) {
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
' > "$PROFILE.new" && mv "$PROFILE.new" "$PROFILE"`, 125, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newProfileFixture(t)
			f.use(f.editor(c.editor))
			code, msg := f.simple("")
			wantCode(t, code, c.code, msg)
			f.editWantStopOrder(c.kept)
		})
	}
}

func TestEditSignalsCaughtUntilFolderRemovedOnSigterm(t *testing.T) {
	f := newProfileFixture(t)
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
	f := newProfileFixture(t)
	f.use(f.editor(`printf 'mounts:\n  /dev/ttyACM0: dev\n  ~/x: dev\n' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 0, msg)
	wantIn(t, msg, "saved "+f.profilePath)
	if got, _ := f.profileText(); !strings.Contains(got, "/dev/ttyACM0: dev") {
		t.Errorf("profile = %q", got)
	}
}

func TestEditDevOnSandboxNodeRefused(t *testing.T) {
	f := newProfileFixture(t)
	f.use(f.editor(`printf 'mounts:\n  /dev/null: dev\n' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "/dev/null")
}

func TestEditWithoutProfile(t *testing.T) {
	f := newEditFixture(t)
	f.use(f.editor(`:`))
	code, msg := f.simple("y\n")
	wantCode(t, code, 125, msg)
	if msg != "masen: no profile for "+f.proj+"; create one with masen --import <file or URL>\n" {
		t.Errorf("stderr = %q", msg)
	}
	if len(f.calls()) != 0 || f.stopCalls != 0 {
		t.Errorf("editor %q, stop %d", f.calls(), f.stopCalls)
	}
	f.wantNothingCreatedTmp()
	if _, err := os.Stat(filepath.Join(f.home, ".config")); err == nil {
		t.Error("the home folder got a .config")
	}
}

func TestEditUnchangedSavesNothing(t *testing.T) {
	f := newEditFixture(t)
	f.existing(goodText)
	f.use(f.editor(`:`))
	code, msg := f.simple("")
	wantCode(t, code, 0, msg)
	wantIn(t, msg, "masen: no changes, "+f.profilePath+" not saved")
	if got, _ := f.profileText(); got != goodText {
		t.Errorf("profile = %q", got)
	}
	f.wantNothingCreatedTmp()
}

// A relative entry and the absolute path of the same folder are duplicates at
// save, and also at the next run.
func TestEditRelativeAndAbsoluteDuplicate(t *testing.T) {
	f := newProfileFixture(t)
	f.use(f.editor(`printf '%s' 'mounts:
  x: ro
  '"$PROJ"'/x: rw
' > "$f"`))
	t.Setenv("PROJ", f.proj)
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	want := `masen: ` + f.profilePath + `: mount "x" (profile) and "` + f.proj + `/x" (profile) both resolve to ` + f.proj + `/x; saved` + "\n"
	if msg != want {
		t.Errorf("stderr = %q, want %q", msg, want)
	}
	if got, _ := f.profileText(); !strings.Contains(got, "/x: rw") {
		t.Errorf("profile = %q, want the edited text", got)
	}
}

// An rw entry that contains the profile folder is saved and reported.
func TestEditRWOverlapsProfileFolder(t *testing.T) {
	f := newProfileFixture(t)
	f.use(f.editor(`printf '%s' 'mounts:
  ~/.config: rw
' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: "+f.profilePath+": ", "overlaps the profile folder", "; saved")
	if got, _ := f.profileText(); !strings.Contains(got, "~/.config: rw") {
		t.Errorf("profile = %q, want the edited text", got)
	}
}

// Save reports the same first error as the next run.
func TestEditReportsFirstProfileError(t *testing.T) {
	f := newProfileFixture(t)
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
// folder.
func (f *editFixture) failAfterSaving() {
	f.save = func(home string, orig profile.Original, data []byte) error {
		if err := profile.Save(home, orig, data); err != nil {
			return err
		}
		return &profile.SyncError{Dir: filepath.Dir(f.profilePath), Err: errors.New("sync failed")}
	}
}

func TestEditSyncErrorAfterSave(t *testing.T) {
	f := newProfileFixture(t)
	f.failAfterSaving()
	f.use(f.editor(`printf '%s' "$GOOD" > "$f"`))
	t.Setenv("GOOD", goodText)
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	want := "masen: " + filepath.Dir(f.profilePath) + ": sync failed; " + f.profilePath + " saved, but may not survive a crash\n"
	if msg != want {
		t.Errorf("stderr = %q, want %q", msg, want)
	}
	if got, _ := f.profileText(); got != goodText {
		t.Errorf("profile = %q, want the edited text", got)
	}
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
}

func TestEditSyncErrorAndInvalidText(t *testing.T) {
	f := newProfileFixture(t)
	f.failAfterSaving()
	f.use(f.editor(`printf '%s' "$BAD" > "$f"`))
	t.Setenv("BAD", badText)
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	lines := strings.SplitAfter(msg, "\n")
	wantSync := "masen: " + filepath.Dir(f.profilePath) + ": sync failed; " + f.profilePath + " saved, but may not survive a crash\n"
	wantCheck := "masen: " + f.profilePath + `: line 1: unknown profile field "bogus"; saved` + "\n"
	if len(lines) != 3 || lines[0] != wantSync || lines[1] != wantCheck || lines[2] != "" {
		t.Errorf("stderr = %q, want %q then %q", msg, wantSync, wantCheck)
	}
	if got, _ := f.profileText(); got != badText {
		t.Errorf("profile = %q, want the edited text", got)
	}
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
}

// manual/import-edit.md quotes the message for a profile that is in place
// after a failed folder sync.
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
	f := newProfileFixture(t)
	f.use(f.editor(`printf 'allow: [new.example]\n' > "$f"`))
	f.save = func(string, profile.Original, []byte) error { return errors.New("disk full") }
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	f.wantOld()
	wantKeptDraft(t, f, msg, "allow: [new.example]\n")
}

func TestEditOversizedKeepsWholeDraft(t *testing.T) {
	f := newProfileFixture(t)
	f.use(f.editor(`head -c 1100000 /dev/zero | tr '\0' '#' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	f.wantOld()
	wantKeptDraft(t, f, msg, strings.Repeat("#", 1100000))
}

// wantKeptDraft checks that one editing folder stays, that msg gives the path
// of its file and that the file holds want.
func wantKeptDraft(t *testing.T, f *editFixture, msg, want string) {
	t.Helper()
	dirs := f.tmpEntries()
	if len(dirs) != 1 {
		t.Fatalf("expected one recovery folder, got %v", dirs)
	}
	path := filepath.Join(f.tmp, dirs[0], filepath.Base(f.profilePath))
	wantIn(t, msg, "not saved, your text is in "+path)
	data, err := os.ReadFile(path)
	if err != nil || string(data) != want {
		t.Fatalf("draft has %d bytes, read error = %v", len(data), err)
	}
}
