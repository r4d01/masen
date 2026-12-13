//go:build integration

package hostrun

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/r4d01/masen/internal/menu"
	"github.com/r4d01/masen/internal/profile"
)

const (
	goodText = "profileId: x\nallow:\n  - example.com\n"
	badText  = "bogus: 1\n"
)

// editFixture is a temporary HOME and TMPDIR plus an editor script. No test
// here is parallel: HOME, TMPDIR, VISUAL and EDITOR are the process's own.
type editFixture struct {
	t                    *testing.T
	home, proj, tmp, rec string
	profilePath          string
	sigch                chan<- os.Signal
	sigReady             chan struct{}

	// Filled by the injected stopNotify: how often it was called, and the
	// masen-edit- entries in TMPDIR at its last call.
	stopCalls  int
	leftAtStop []string

	// The injected isTerminal and menu. By default no file is a terminal and
	// a call of the menu fails the test.
	stdinTTY, stderrTTY bool
	menuFn              func(title string, rows []string, color bool, signals <-chan os.Signal) (menu.Result, error)
	menuCalls           int
	menuTitle           string
	menuMode            menu.Mode
	menuRows            []string
	menuColor           bool
	menuSignals         <-chan os.Signal
	menuNotified        bool // notify had been called when the menu ran
}

// envFor builds the editEnv with the fixture's terminal and menu stand-ins.
func (f *editFixture) envFor(stdin, stdout, stderr *os.File, notify func(chan<- os.Signal, ...os.Signal)) editEnv {
	return editEnv{
		stdin: stdin, stdout: stdout, stderr: stderr,
		getenv: os.Getenv, lookPath: lookPathOrFail,
		notify:     notify,
		stopNotify: f.editStopNotify,
		isTerminal: func(x *os.File) bool {
			return x == stdin && f.stdinTTY || x == stderr && f.stderrTTY
		},
		menu: func(_, _ *os.File, mode menu.Mode, title string, rows []string, color bool, signals <-chan os.Signal) (menu.Result, error) {
			f.menuCalls++
			if f.menuFn == nil {
				f.t.Error("the menu was called")
				return menu.Result{}, nil
			}
			f.menuMode, f.menuTitle, f.menuRows, f.menuColor, f.menuSignals = mode, title, rows, color, signals
			f.menuNotified = f.sigch != nil
			return f.menuFn(title, rows, color, signals)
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

// editor writes a script that records its arguments, sets f to the copy's
// path (its last argument) and then runs body. It returns the script's path.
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

// run calls editWith for profile p. stdin and stderr are files; the injected
// notify records the channel so tests can send signals into it.
func (f *editFixture) run(stdin, stderr *os.File) int {
	f.sigReady = make(chan struct{})
	return editWith(editConfig{Home: f.home, Cwd: f.proj}, f.envFor(stdin, nil, stderr,
		func(c chan<- os.Signal, _ ...os.Signal) {
			f.sigch = c
			close(f.sigReady)
		}))
}

// editStopNotify records what is in TMPDIR when signals stop being caught.
func (f *editFixture) editStopNotify(chan<- os.Signal) {
	f.stopCalls++
	f.leftAtStop = nil
	for _, n := range f.tmpEntries() {
		if strings.HasPrefix(n, "masen-edit-") {
			f.leftAtStop = append(f.leftAtStop, n)
		}
	}
}

func lookPathOrFail(name string) (string, error) {
	if strings.Contains(name, "/") {
		return name, nil
	}
	return exec.LookPath(name)
}

// simple runs an edit with answers as stdin (empty: end of input) and returns
// the exit code and everything written to stderr.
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
	code := editWith(editConfig{Home: f.home, Cwd: f.proj}, f.envFor(in, devnull, errf,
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

func TestEditNewProfileSaved(t *testing.T) {
	f := newEditFixture(t)
	f.use(f.editor(`printf '%s' 'profileId: x
allow:
  - example.com
' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 0, msg)
	if msg != "saved "+f.profilePath+"\n" {
		t.Errorf("stderr = %q", msg)
	}
	if got, _ := f.profileText(); got != goodText {
		t.Errorf("profile = %q", got)
	}
	for path, want := range map[string]os.FileMode{
		f.profilePath:                             0o600,
		filepath.Dir(f.profilePath):               0o700,
		filepath.Dir(filepath.Dir(f.profilePath)): 0o700,
	} {
		if st, err := os.Stat(path); err != nil || st.Mode().Perm() != want {
			t.Errorf("%s: %v %v", path, st, err)
		}
	}
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
	// The copy has the profile's base name, and its folder is private.
	if c := f.calls(); len(c) != 1 || filepath.Base(c[0]) != filepath.Base(f.profilePath) || !strings.Contains(c[0], "masen-edit-") {
		t.Errorf("calls = %q", c)
	}
}

func TestEditDefaultProfileUsesFolder(t *testing.T) {
	f := newEditFixture(t)
	f.use(f.editor(`printf '%s' 'profileId: x
allow:
  - example.com
' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 0, msg)
	wantIn(t, msg, "saved "+filepath.Join(f.home, ".config", "masen", "project-"))
}

func TestEditExistingReplaced(t *testing.T) {
	f := newEditFixture(t)
	f.existing(badText) // an invalid profile can still be opened and fixed
	f.use(f.editor(`cat "$f" | grep -q bogus && printf '%s' 'profileId: x
allow:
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

func TestEditUnchangedCreatesNothing(t *testing.T) {
	f := newEditFixture(t)
	f.use(f.editor(`:`))
	code, msg := f.simple("")
	wantCode(t, code, 0, msg)
	wantIn(t, msg, "masen: no changes, "+f.profilePath+" not saved")
	if _, err := os.Stat(filepath.Join(f.home, ".config")); !os.IsNotExist(err) {
		t.Errorf("~/.config was created: %v", err)
	}
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
}

func TestEditVisualBeatsEditor(t *testing.T) {
	f := newEditFixture(t)
	good := f.editor(`printf '%s' 'profileId: x
allow:
  - example.com
' > "$f"`)
	f.t.Setenv("EDITOR", "/nonexistent/editor")
	f.t.Setenv("VISUAL", good)
	code, msg := f.simple("")
	wantCode(t, code, 0, msg)
}

func TestEditEditorArguments(t *testing.T) {
	f := newEditFixture(t)
	f.t.Setenv("VISUAL", f.editor(`:`)+" --wait")
	code, msg := f.simple("")
	wantCode(t, code, 0, msg)
	c := f.calls()
	if len(c) != 1 || !strings.HasPrefix(c[0], "--wait ") || !strings.HasSuffix(c[0], "/"+filepath.Base(f.profilePath)) {
		t.Errorf("calls = %q", c)
	}
}

func TestEditMissingEditor(t *testing.T) {
	f := newEditFixture(t)
	f.t.Setenv("EDITOR", "masen-no-such-editor")
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, `masen: editor "masen-no-such-editor" (from $EDITOR) not found: install it or set VISUAL or EDITOR`)
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
}

func TestEditEditorFailsSavesNothing(t *testing.T) {
	f := newEditFixture(t)
	f.use(f.editor(`printf '%s' 'profileId: x
allow:
  - example.com
' > "$f"
exit 3`))
	code, msg := f.simple("y\n")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: editor exited with status 3; "+f.profilePath+" not changed")
	if _, ok := f.profileText(); ok {
		t.Error("profile was created")
	}
	if len(f.calls()) != 1 {
		t.Error("editor reopened after a failure")
	}
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
}

func TestEditEditorKilledBySignal(t *testing.T) {
	f := newEditFixture(t)
	f.use(f.editor(`kill -KILL $$`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: editor exited with status 137; ")
}

// The script's first run writes invalid text; its second run checks the copy
// still holds that text and fixes it.
const reopenBody = `n=$(wc -l < '%REC%')
if [ "$n" = 1 ]; then printf '%s' 'bogus: 1
' > "$f"; else grep -q bogus "$f" || exit 9; printf '%s' 'profileId: x
allow:
  - example.com
' > "$f"; fi`

func (f *editFixture) reopenEditor() string {
	return f.editor(strings.ReplaceAll(reopenBody, "%REC%", f.rec))
}

func TestEditInvalidThenYesReopens(t *testing.T) {
	for _, answer := range []string{"y\n", "YES\n", " Yes \n"} {
		f := newEditFixture(t)
		f.use(f.reopenEditor())
		code, msg := f.simple(answer)
		wantCode(t, code, 0, msg)
		wantIn(t, msg, "masen: "+f.profilePath+": ", "edit again? [y/N] ", "saved "+f.profilePath)
		if got, _ := f.profileText(); got != goodText {
			t.Errorf("%q: profile = %q", answer, got)
		}
		if n := f.tmpEntries(); len(n) != 0 {
			t.Errorf("TMPDIR not empty: %v", n)
		}
	}
}

func TestEditInvalidDeclined(t *testing.T) {
	for _, answer := range []string{"n\n", "\n", "", "yep\n", "y"} {
		for _, existing := range []bool{false, true} {
			f := newEditFixture(t)
			if existing {
				f.existing("profileId: x\nallow:\n  - old.example\n")
			}
			f.use(f.reopenEditor())
			code, msg := f.simple(answer)
			if answer == "y" { // "y" then end of input is still a yes: the editor reopens
				wantCode(t, code, 0, msg)
				continue
			}
			wantCode(t, code, 125, msg)
			wantIn(t, msg, "edit again? [y/N] ", f.profilePath+" not changed\n")
			got, ok := f.profileText()
			switch {
			case existing && got != "profileId: x\nallow:\n  - old.example\n":
				t.Errorf("profile changed: %q", got)
			case !existing && ok:
				t.Error("profile created")
			}
			if n := f.tmpEntries(); len(n) != 0 {
				t.Errorf("TMPDIR not empty: %v", n)
			}
		}
	}
}

func TestEditSpecCheckRefusesText(t *testing.T) {
	f := newEditFixture(t)
	f.use(f.editor(`printf '%s' 'mounts:
  /a: ro
  /a/: rw
' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "edit again? [y/N] ")
	if _, ok := f.profileText(); ok {
		t.Error("profile created")
	}
}

func TestEditOversizeIsInvalidText(t *testing.T) {
	f := newEditFixture(t)
	f.use(f.editor(`head -c 1100000 /dev/zero | tr '\0' '#' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "larger than 1048576 bytes", "edit again? [y/N] ")
}

func TestEditCopyReplacedByNonFile(t *testing.T) {
	f := newEditFixture(t)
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
	f := newEditFixture(t)
	f.existing("profileId: x\nallow:\n  - old.example\n")
	f.use(f.editor(`umask 077
printf '%s' 'profileId: x
allow:
  - mine.example
' > "$f"
printf '%s' 'profileId: x
allow:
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
	if b, _ := os.ReadFile(copyPath); string(b) != "profileId: x\nallow:\n  - mine.example\n" {
		t.Errorf("copy = %q", b)
	}
	if got, _ := f.profileText(); got != "profileId: x\nallow:\n  - theirs.example\n" {
		t.Errorf("profile = %q", got)
	}
}

// waitFor polls until cond holds or the deadline passes.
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
	f := newEditFixture(t)
	ready := filepath.Join(f.tmp, "..", "ready")
	f.use(f.editor(`printf '%s' 'profileId: x
allow:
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
	if _, ok := f.profileText(); ok {
		t.Error("profile was created")
	}
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
}

func TestEditSigintWhileEditorRunsIsDropped(t *testing.T) {
	f := newEditFixture(t)
	ready := filepath.Join(f.tmp, "..", "ready")
	f.use(f.editor(`touch '` + ready + `'
i=0; while [ ! -e '` + ready + `.go' ] && [ $i -lt 500 ]; do sleep 0.01; i=$((i+1)); done
printf '%s' 'profileId: x
allow:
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

// signalAtPrompt runs editWith with pipes as stdin and stderr, sends sig once
// prompt is printed, and returns the exit code and everything printed. Stdin
// stays open until editWith has returned.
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

// Signals at the reopen prompt abort at once, though stdin stays open.
func TestEditSignalAtPrompt(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT, syscall.SIGHUP} {
		for _, existing := range []bool{false, true} {
			name := sig.String()
			if existing {
				name += "/existing"
			}
			t.Run(name, func(t *testing.T) {
				f := newEditFixture(t)
				if existing {
					f.existing("profileId: x\nallow:\n  - old.example\n")
				}
				f.use(f.editor(`printf '%s' 'bogus: 1
' > "$f"`))
				code, out := f.signalAtPrompt("edit again? [y/N] ", sig)
				wantCode(t, code, 125, out)
				wantIn(t, out, "masen: received "+signalName(sig)+"; "+f.profilePath+" not changed")
				got, ok := f.profileText()
				if existing && got != "profileId: x\nallow:\n  - old.example\n" || !existing && ok {
					t.Errorf("profile changed: %q %v", got, ok)
				}
				if n := f.tmpEntries(); len(n) != 0 {
					t.Errorf("TMPDIR not empty: %v", n)
				}
			})
		}
	}
}

// editWantStopOrder checks that stopNotify ran once, after the editing folder
// was removed (or while it was kept, for the conflict).
func (f *editFixture) editWantStopOrder(keptFolder bool) {
	f.t.Helper()
	if f.stopCalls != 1 {
		f.t.Fatalf("stopNotify called %d times, want 1", f.stopCalls)
	}
	if keptFolder && len(f.leftAtStop) != 1 || !keptFolder && len(f.leftAtStop) != 0 {
		f.t.Errorf("masen-edit- folders at stopNotify = %v, keptFolder = %v", f.leftAtStop, keptFolder)
	}
}

// Signals stay caught until the editing folder is removed.
func TestEditSignalsCaughtUntilFolderRemoved(t *testing.T) {
	cases := []struct {
		name   string
		editor string
		code   int
		kept   bool
	}{
		{"saved", `printf '%s' 'profileId: x
allow:
  - example.com
' > "$f"`, 0, false},
		{"no changes", `:`, 0, false},
		{"editor fails", `exit 3`, 125, false},
		{"conflict", `umask 077
printf '%s' 'profileId: x
allow:
  - mine.example
' > "$f"
printf '%s' 'profileId: x
allow:
  - theirs.example
' > "$PROFILE.new" && mv "$PROFILE.new" "$PROFILE"`, 125, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newEditFixture(t)
			if c.kept {
				f.existing("profileId: x\nallow:\n  - old.example\n")
			}
			f.use(f.editor(c.editor))
			code, msg := f.simple("")
			wantCode(t, code, c.code, msg)
			f.editWantStopOrder(c.kept)
		})
	}
}

func TestEditSignalsCaughtUntilFolderRemovedOnSigterm(t *testing.T) {
	f := newEditFixture(t)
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

// --- starting text and the menu ---

// starterEditor records the copy's content into f.rec+".copy" and leaves it.
func (f *editFixture) starterEditor() {
	f.use(f.editor(`cp "$f" '` + f.rec + `.copy'`))
}

func (f *editFixture) recordedCopy() string {
	b, _ := os.ReadFile(f.rec + ".copy")
	return string(b)
}

func (f *editFixture) pick(res menu.Result, err error) {
	f.menuFn = func(string, []string, bool, <-chan os.Signal) (menu.Result, error) { return res, err }
}

// wantNothingCreated checks that TMPDIR is empty and the home folder got no
// .config.
func (f *editFixture) wantNothingCreated() {
	f.t.Helper()
	f.wantNothingCreatedTmp()
	if _, err := os.Stat(filepath.Join(f.home, ".config")); err == nil {
		f.t.Error("the home folder got a .config")
	}
}

func claudeIndex(t *testing.T) int {
	for i, s := range profile.Starters() {
		if s.Name == "Claude" {
			return i
		}
	}
	t.Fatal("no Claude starter")
	return -1
}

func TestEditTemplateWithoutBothTerminals(t *testing.T) {
	for _, tc := range []struct{ in, err bool }{{false, false}, {true, false}, {false, true}} {
		f := newEditFixture(t)
		f.stdinTTY, f.stderrTTY = tc.in, tc.err
		f.starterEditor()
		code, msg := f.simple("")
		wantCode(t, code, 0, msg)
		if f.menuCalls != 0 {
			t.Errorf("%+v: menu called", tc)
		}
		if got, want := f.recordedCopy(), string(profile.Template(f.proj)); got != want {
			t.Errorf("%+v: copy is not the template", tc)
		}
		wantIn(t, msg, "no changes, "+f.profilePath+" not saved")
		f.wantNothingCreated()
	}
}

func TestEditMenuClaudeStartsFromStarterText(t *testing.T) {
	f := newEditFixture(t)
	f.stdinTTY, f.stderrTTY = true, true
	f.pick(menu.Result{Selected: []int{claudeIndex(t)}}, nil)
	f.starterEditor()
	code, msg := f.simple("y\n")
	wantCode(t, code, 0, msg)
	if got, want := f.recordedCopy(), string(profile.StarterText(f.proj, []string{"Claude"})); got != want {
		t.Errorf("copy = %q, want %q", got, want)
	}
	wantIn(t, msg, "save it unchanged? [y/N] ", "saved "+f.profilePath)
	if got, _ := f.profileText(); got != f.recordedCopy() {
		t.Errorf("profile = %q", got)
	}
	fi, err := os.Stat(f.profilePath)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("profile mode: %v %v", fi, err)
	}
	f.wantNothingCreatedTmp()
	// The menu was given the rows, the title, the colour decision and the
	// fixture's channel, after notify.
	if f.menuMode != menu.Checkbox {
		t.Errorf("mode = %v", f.menuMode)
	}
	if want := "masen: new profile " + f.profilePath + "\nStart from (arrows move, Space selects, Enter confirms, Esc cancels):"; f.menuTitle != want {
		t.Errorf("title = %q", f.menuTitle)
	}
	rows := starterRows(profile.Starters())
	if strings.Join(f.menuRows, "\n") != strings.Join(rows, "\n") {
		t.Errorf("rows = %q", f.menuRows)
	}
	if !f.menuNotified {
		t.Error("notify had not been called before the menu")
	}
	if reflect.ValueOf(f.menuSignals).Pointer() != reflect.ValueOf(f.sigch).Pointer() {
		t.Error("the menu got another channel than notify")
	}
}

func (f *editFixture) wantNothingCreatedTmp() {
	f.t.Helper()
	if n := f.tmpEntries(); len(n) != 0 {
		f.t.Errorf("TMPDIR not empty: %v", n)
	}
}

func TestEditMenuColor(t *testing.T) {
	for _, noColor := range []string{"", "1"} {
		f := newEditFixture(t)
		t.Setenv("NO_COLOR", noColor)
		f.stdinTTY, f.stderrTTY = true, true
		f.pick(menu.Result{}, nil)
		f.starterEditor()
		f.simple("")
		if f.menuColor != (noColor == "") {
			t.Errorf("NO_COLOR=%q: color = %v", noColor, f.menuColor)
		}
	}
}

func TestEditMenuNothingSelectedGivesTemplate(t *testing.T) {
	f := newEditFixture(t)
	f.stdinTTY, f.stderrTTY = true, true
	f.pick(menu.Result{}, nil)
	f.starterEditor()
	code, msg := f.simple("y\n")
	wantCode(t, code, 0, msg)
	if f.menuCalls != 1 {
		t.Errorf("menu calls = %d", f.menuCalls)
	}
	if got, want := f.recordedCopy(), string(profile.Template(f.proj)); got != want {
		t.Error("copy is not the template")
	}
	if strings.Contains(msg, "save it unchanged?") {
		t.Errorf("asked for the template: %s", msg)
	}
	wantIn(t, msg, "no changes, "+f.profilePath+" not saved")
	f.wantNothingCreated()
}

func TestEditMenuCancelled(t *testing.T) {
	f := newEditFixture(t)
	f.stdinTTY, f.stderrTTY = true, true
	f.pick(menu.Result{Cancelled: true}, nil)
	f.starterEditor()
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: cancelled; "+f.profilePath+" not changed")
	if len(f.calls()) != 0 {
		t.Error("the editor ran")
	}
	f.wantNothingCreated()
}

func TestEditMenuSignalResult(t *testing.T) {
	f := newEditFixture(t)
	f.stdinTTY, f.stderrTTY = true, true
	f.pick(menu.Result{Signal: syscall.SIGTERM}, nil)
	f.starterEditor()
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: received SIGTERM; "+f.profilePath+" not changed")
	f.wantNothingCreated()
	if f.stopCalls != 1 {
		t.Errorf("stopNotify calls = %d", f.stopCalls)
	}
}

func TestEditMenuError(t *testing.T) {
	f := newEditFixture(t)
	f.stdinTTY, f.stderrTTY = true, true
	f.pick(menu.Result{}, os.ErrInvalid)
	f.starterEditor()
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: "+os.ErrInvalid.Error()+"; "+f.profilePath+" not changed")
	f.wantNothingCreated()
}

func TestEditExistingNeverCallsMenu(t *testing.T) {
	f := newEditFixture(t)
	f.stdinTTY, f.stderrTTY = true, true
	f.existing(goodText)
	f.starterEditor()
	code, msg := f.simple("y\n")
	wantCode(t, code, 0, msg)
	if f.menuCalls != 0 {
		t.Error("menu called")
	}
	if strings.Contains(msg, "save it unchanged?") {
		t.Errorf("asked for an existing profile: %s", msg)
	}
	wantIn(t, msg, "no changes, "+f.profilePath+" not saved")
}

func TestEditSaveUnchangedAnswers(t *testing.T) {
	for _, tc := range []struct {
		answers string
		saved   bool
	}{{"y\n", true}, {"YES\n", true}, {"n\n", false}, {"\n", false}, {"", false}, {"maybe\n", false}} {
		f := newEditFixture(t)
		f.stdinTTY, f.stderrTTY = true, true
		f.pick(menu.Result{Selected: []int{claudeIndex(t)}}, nil)
		f.starterEditor()
		code, msg := f.simple(tc.answers)
		wantCode(t, code, 0, msg)
		wantIn(t, msg, "save it unchanged? [y/N] ")
		_, ok := f.profileText()
		if ok != tc.saved {
			t.Errorf("%q: saved = %v", tc.answers, ok)
		}
		if tc.saved {
			wantIn(t, msg, "saved "+f.profilePath)
		} else {
			wantIn(t, msg, "no changes, "+f.profilePath+" not saved")
			f.wantNothingCreated()
		}
		f.wantNothingCreatedTmp()
	}
}

func TestEditSignalAtSaveUnchangedPrompt(t *testing.T) {
	f := newEditFixture(t)
	// Both must be terminals for the menu; the stand-in answers for the pipes.
	f.stdinTTY, f.stderrTTY = true, true
	f.pick(menu.Result{Selected: []int{claudeIndex(t)}}, nil)
	f.starterEditor()
	code, out := f.signalAtPrompt("save it unchanged? [y/N] ", syscall.SIGINT)
	wantCode(t, code, 125, out)
	wantIn(t, out, "masen: received SIGINT; "+f.profilePath+" not changed")
	f.wantNothingCreated()
}

func TestEditInvalidStarterThenRestoredAsksAgain(t *testing.T) {
	f := newEditFixture(t)
	f.stdinTTY, f.stderrTTY = true, true
	f.pick(menu.Result{Selected: []int{claudeIndex(t)}}, nil)
	starter := string(profile.StarterText(f.proj, []string{"Claude"}))
	// First run: break the text. Second run: put the starting text back.
	f.use(f.editor(`if [ -e '` + f.rec + `.seen' ]; then cat > "$f" <<'EOF'
` + starter + `EOF
else
  : > '` + f.rec + `.seen'
  printf 'bogus: 1\n' > "$f"
fi`))
	code, msg := f.simple("y\ny\n")
	wantCode(t, code, 0, msg)
	if n := strings.Count(msg, "edit again? [y/N] "); n != 1 {
		t.Errorf("edit again asked %d times: %s", n, msg)
	}
	wantIn(t, msg, "save it unchanged? [y/N] ", "saved "+f.profilePath)
	if got, _ := f.profileText(); got != starter {
		t.Errorf("profile = %q", got)
	}
}

// --- dev entries ---

func TestEditDevEntriesSaved(t *testing.T) {
	f := newEditFixture(t)
	f.use(f.editor(`printf 'profileId: x\nmounts:\n  /dev/ttyACM0: dev\n  ~/x: dev\n' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 0, msg)
	wantIn(t, msg, "saved "+f.profilePath)
	if got, _ := f.profileText(); !strings.Contains(got, "/dev/ttyACM0: dev") {
		t.Errorf("profile = %q", got)
	}
}

func TestEditDevOnSandboxNodeRefused(t *testing.T) {
	f := newEditFixture(t)
	f.use(f.editor(`printf 'profileId: x\nmounts:\n  /dev/null: dev\n' > "$f"`))
	code, msg := f.simple("n\n")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "/dev/null", "edit again? [y/N] ")
	if _, ok := f.profileText(); ok {
		t.Error("profile saved")
	}
}
