//go:build integration

package hostrun

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/r4d01/masen/internal/profile"

	"github.com/r4d01/masen/internal/source"
)

const importTemplate = "mounts:\n  ${masen.WorkingDirectory}: rw\n  ~/.claude/projects/${masen.ClaudeCodeEscapedWorkingDirectoryPath}: rw\nallow:\n  - example.com\n"

// importFixture is a fixture with a project folder, no profile and a local
// template.
func newImportFixture(t *testing.T, template string) *editFixture {
	t.Helper()
	f := newEditFixture(t)
	p := filepath.Join(t.TempDir(), "t.yaml.tmpl")
	if err := os.WriteFile(p, []byte(template), 0o600); err != nil {
		t.Fatal(err)
	}
	f.importSrc = p
	f.readSource = source.Reader{}.Read
	return f
}

// importedText is what the editor sees for importTemplate. The variables
// stay.
func (f *editFixture) importedText() string {
	return "# masen profile for " + f.proj + "\n" + importTemplate
}

func (f *editFixture) wantNoProfile() {
	f.t.Helper()
	if _, ok := f.profileText(); ok {
		f.t.Error("a profile was created")
	}
	if _, err := os.Stat(filepath.Join(f.home, ".config")); err == nil {
		f.t.Error("the home folder got a .config")
	}
	f.wantNothingCreatedTmp()
}

func TestImportEditedAndSaved(t *testing.T) {
	for _, umask := range []string{"022", "002"} {
		f := newImportFixture(t, importTemplate)
		// The editor sees the first line plus the expanded text, and it adds a
		// comment.
		f.use(f.editor(`umask ` + umask + `
cp "$f" '` + f.rec + `.seen'
echo '# edited' >> "$f"`))
		code, msg := f.simple("")
		wantCode(t, code, 0, msg)
		wantIn(t, msg, "saved "+f.profilePath)
		seen, _ := os.ReadFile(f.rec + ".seen")
		if string(seen) != f.importedText() {
			t.Errorf("editor saw %q, want %q", seen, f.importedText())
		}
		got, _ := f.profileText()
		if got != f.importedText()+"# edited\n" {
			t.Errorf("profile = %q", got)
		}
		for path, mode := range map[string]os.FileMode{
			f.profilePath:                             0o600,
			filepath.Dir(f.profilePath):               0o700,
			filepath.Dir(filepath.Dir(f.profilePath)): 0o700,
		} {
			st, err := os.Stat(path)
			if err != nil || st.Mode().Perm() != mode {
				t.Errorf("%s: %v, %v; want %v", path, st, err, mode)
			}
		}
		f.wantNothingCreatedTmp()
	}
}

const importPrompt = "Imported profile has not been modified. Do you want to use it anyway? [y/N] "

func TestImportUnchangedYesSaves(t *testing.T) {
	for _, answer := range []string{"y\n", "YES\n"} {
		f := newImportFixture(t, importTemplate)
		f.use(f.editor(`:`))
		code, msg := f.simple(answer)
		wantCode(t, code, 0, msg)
		wantIn(t, msg, importPrompt, "saved "+f.profilePath)
		if got, _ := f.profileText(); got != f.importedText() {
			t.Errorf("profile = %q", got)
		}
	}
}

func TestImportUnchangedAnythingElseSavesNothing(t *testing.T) {
	for _, answer := range []string{"n\n", "\n", "", "yep\n"} {
		f := newImportFixture(t, importTemplate)
		f.use(f.editor(`:`))
		code, msg := f.simple(answer)
		wantCode(t, code, 0, msg)
		wantIn(t, msg, importPrompt, "masen: no changes, "+f.profilePath+" not saved")
		f.wantNoProfile()
	}
}

func TestImportSignalAtQuestion(t *testing.T) {
	f := newImportFixture(t, importTemplate)
	f.use(f.editor(`:`))
	code, out := f.signalAtPrompt(importPrompt, syscall.SIGINT)
	wantCode(t, code, 125, out)
	wantIn(t, out, "masen: received "+unix.SignalName(syscall.SIGINT)+"; "+f.profilePath+" not changed")
	f.wantNoProfile()
}

// An invalid imported text is saved as it is, and the first error is printed.
func TestImportInvalidTextIsSaved(t *testing.T) {
	f := newImportFixture(t, importTemplate)
	f.use(f.editor(`echo 'bogus: 1' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: "+f.profilePath+": ")
	if !strings.HasSuffix(msg, "; saved\n") {
		t.Errorf("stderr = %q", msg)
	}
	if got, _ := f.profileText(); got != "bogus: 1\n" {
		t.Errorf("profile = %q", got)
	}
}

// An entrypoint command without a program is rejected with its line, and the
// text is saved.
func TestImportInvalidEntrypointCommand(t *testing.T) {
	f := newImportFixture(t, importTemplate)
	f.use(f.editor(`printf 'entrypoints:\n  - name: a\n    command: [""]\n' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: "+f.profilePath+": line 3: entrypoint command needs a program name as its first element; saved")
}

func TestImportExistingProfile(t *testing.T) {
	for _, text := range []string{goodText, badText} {
		f := newImportFixture(t, importTemplate)
		f.readSource = nil // the test fails when this is called
		f.existing(text)
		f.use(f.editor(`:`))
		code, msg := f.simple("y\n")
		wantCode(t, code, 125, msg)
		want := "masen: " + f.profilePath + " already exists; edit it with masen --edit, or remove it to import again\n"
		if msg != want {
			t.Errorf("stderr = %q, want %q", msg, want)
		}
		if got, _ := f.profileText(); got != text {
			t.Errorf("profile = %q", got)
		}
		if len(f.calls()) != 0 {
			t.Error("editor started")
		}
		f.wantNothingCreatedTmp()
	}
}

func TestImportRefusedBeforeReading(t *testing.T) {
	notTemplate := filepath.Join(t.TempDir(), "x.yaml")
	if err := os.WriteFile(notTemplate, []byte("allow: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for src, want := range map[string]string{
		"http://h/x.yaml.tmpl": "masen: --import takes a local file or an https:// URL, not http://h/x.yaml.tmpl\n",
		notTemplate:            "masen: " + notTemplate + " is not a profile template: --import takes a .yaml.tmpl file\n",
	} {
		f := newImportFixture(t, importTemplate)
		f.importSrc = src
		f.readSource = nil
		code, msg := f.simple("")
		wantCode(t, code, 125, msg)
		if msg != want {
			t.Errorf("stderr = %q, want %q", msg, want)
		}
		f.wantNoProfile()
	}
}

func TestImportRefusedProfileFolder(t *testing.T) {
	f := newImportFixture(t, importTemplate)
	f.readSource = nil
	dir := filepath.Join(f.home, ".config", "masen")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o770); err != nil {
		t.Fatal(err)
	}
	f.use(f.editor(`:`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, dir, "chmod")
	if len(f.calls()) != 0 {
		t.Error("editor started")
	}
	f.wantNothingCreatedTmp()
}

func TestImportCannotReadSource(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "p.yaml.tmpl")
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(dir, "d.yaml.tmpl")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{filepath.Join(dir, "missing.yaml.tmpl"), folder, fifo} {
		f := newImportFixture(t, importTemplate)
		f.importSrc = src
		f.use(f.editor(`:`))
		done := make(chan struct{})
		var code int
		var msg string
		go func() { code, msg = f.simple(""); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: import did not return", src)
		}
		wantCode(t, code, 125, msg)
		wantIn(t, msg, "masen: cannot read "+src+": ", "; "+f.profilePath+" not created\n")
		if len(f.calls()) != 0 {
			t.Error("editor started")
		}
		f.wantNoProfile()
	}
}

// An unknown variable is not an import error. The text is saved as it is
// written, and the check names the profile, the line and the variable.
func TestImportUnknownVariableIsSaved(t *testing.T) {
	f := newImportFixture(t, "mounts:\n  a: ro\n  ${masen.Foo}: ro\n")
	f.use(f.editor(`:`))
	code, msg := f.simple("y\n")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: "+f.profilePath+": line 4: unknown variable ${masen.Foo}. Use one of: ", "; saved\n")
	if got, _ := f.profileText(); got != "# masen profile for "+f.proj+"\nmounts:\n  a: ro\n  ${masen.Foo}: ro\n" {
		t.Errorf("profile = %q", got)
	}
}

// A folder with '#', ':' or a quote keeps working. The saved text holds the
// variable, and the check expands it after the YAML decode.
func TestImportFolderWithYAMLCharacters(t *testing.T) {
	f := newImportFixture(t, "mounts:\n  ${masen.WorkingDirectory}: rw\n")
	dir := filepath.Join(f.home, `a#b:c"d`)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	f.proj = dir
	f.profilePath = filepath.Join(f.home, ".config", "masen", profile.FileName(dir))
	f.use(f.editor(`:`))
	code, msg := f.simple("y\n")
	wantCode(t, code, 0, msg)
	if got, _ := f.profileText(); got != "# masen profile for "+dir+"\nmounts:\n  ${masen.WorkingDirectory}: rw\n" {
		t.Errorf("profile = %q", got)
	}
}

func TestImportFromURL(t *testing.T) {
	f := newImportFixture(t, "")
	f.importSrc = "https://example.test/t.yaml.tmpl"
	var asked []string
	f.readSource = func(src string) ([]byte, error) {
		asked = append(asked, src)
		return []byte(importTemplate), nil
	}
	f.use(f.editor(`cp "$f" '` + f.rec + `.seen'`))
	code, msg := f.simple("y\n")
	wantCode(t, code, 0, msg)
	if len(asked) != 1 || asked[0] != f.importSrc {
		t.Errorf("read %q", asked)
	}
	if got, _ := f.profileText(); got != f.importedText() {
		t.Errorf("profile = %q", got)
	}
}

func TestImportConflictKeepsCopy(t *testing.T) {
	f := newImportFixture(t, importTemplate)
	f.use(f.editor(`umask 077
echo "# mine" >> "$f"
mkdir -p "$(dirname "$PROFILE")" && printf '%s' 'allow:
  - theirs.example
' > "$PROFILE" && chmod 600 "$PROFILE"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	ents := f.tmpEntries()
	if len(ents) != 1 {
		t.Fatalf("TMPDIR = %v; stderr %q", ents, msg)
	}
	copyPath := filepath.Join(f.tmp, ents[0], filepath.Base(f.profilePath))
	wantIn(t, msg, "masen: "+f.profilePath+" changed while you were editing; your text is in "+copyPath)
	if got, _ := f.profileText(); got != "allow:\n  - theirs.example\n" {
		t.Errorf("profile = %q", got)
	}
	if b, _ := os.ReadFile(copyPath); !strings.HasSuffix(string(b), "# mine\n") {
		t.Errorf("copy = %q", b)
	}
}

// A project inside the profile folder is rejected before the template is
// read. No file is written.
func TestImportRefusedProjectInConfigFolder(t *testing.T) {
	f := newImportFixture(t, importTemplate)
	f.readSource = nil // the test fails when the template is read
	f.proj = filepath.Join(f.home, ".config", "masen", "sub")
	if err := os.MkdirAll(f.proj, 0o700); err != nil {
		t.Fatal(err)
	}
	f.profilePath = filepath.Join(f.home, ".config", "masen", profile.FileName(f.proj))
	f.use(f.editor(`:`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	cfg := filepath.Join(f.home, ".config", "masen")
	want := "masen: " + f.proj + ": the current folder overlaps the profile folder " + cfg +
		". Fix: run masen from a folder that doesn't contain or lie inside " + cfg + "\n"
	if msg != want {
		t.Errorf("stderr = %q, want %q", msg, want)
	}
	if _, ok := f.profileText(); ok {
		t.Error("a profile was created")
	}
	if len(f.calls()) != 0 {
		t.Error("editor started")
	}
	f.wantNothingCreatedTmp()
}

func TestImportSaveErrorKeepsDraft(t *testing.T) {
	f := newImportFixture(t, importTemplate)
	f.use(f.editor(`printf 'allow: [new.example]\n' > "$f"`))
	f.save = func(string, profile.Original, []byte) error { return errors.New("disk full") }
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	if _, err := os.Stat(f.profilePath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("profile stat error = %v, want not exist", err)
	}
	wantKeptDraft(t, f, msg, "allow: [new.example]\n")
}

func TestImportOversizedSkipsPrompt(t *testing.T) {
	f := newImportFixture(t, "allow:\n  - example.com\n"+strings.Repeat("#", 1<<20-100))
	f.use(f.editor(`true`))
	code, msg := f.simple("y\n")
	wantCode(t, code, 125, msg)
	if strings.Contains(msg, "[y/N]") {
		t.Errorf("prompt shown: %q", msg)
	}
	wantIn(t, msg, "not saved, your text is in ")
}

// The answer to the question does not share a line with the error that
// follows when the input is not a terminal.
func TestImportUnchangedErrorStartsOnOwnLine(t *testing.T) {
	f := newImportFixture(t, "env:\n  - HOME\n")
	f.use(f.editor(`:`))
	code, msg := f.simple("y\n")
	wantCode(t, code, 125, msg)
	want := importPrompt + "\nmasen: " + f.profilePath + ": env name \"HOME\" is set by masen itself and can't be listed in the profile; saved\n"
	if msg != want {
		t.Errorf("stderr = %q, want %q", msg, want)
	}
}

// newFolderFixture is a fixture whose import source is a second project
// folder. The folder has a profile with the given text and mode.
func newFolderFixture(t *testing.T, text string, mode os.FileMode) (f *editFixture, other string) {
	t.Helper()
	f = newEditFixture(t)
	other = filepath.Join(f.home, "other")
	if err := os.Mkdir(other, 0o700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(f.home, ".config", "masen", profile.FileName(other))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
	f.importSrc = other
	f.readSource = nil // a folder is not read as a template
	return f, other
}

func TestImportFromFolder(t *testing.T) {
	f, other := newFolderFixture(t, "# masen profile for /somewhere\nmounts:\n  ${masen.WorkingDirectory}: rw\n", 0o600)
	f.use(f.editor(`:`))
	code, msg := f.simple("y\n")
	wantCode(t, code, 0, msg)
	want := "# masen profile for " + f.proj + "\nmounts:\n  ${masen.WorkingDirectory}: rw\n"
	if got, _ := f.profileText(); got != want {
		t.Errorf("profile = %q, want %q (source %s)", got, want, other)
	}
}

func TestImportFromFolderDeclined(t *testing.T) {
	f, _ := newFolderFixture(t, "allow:\n  - example.com\n", 0o600)
	f.use(f.editor(`:`))
	code, msg := f.simple("n\n")
	wantCode(t, code, 0, msg)
	wantIn(t, msg, "no changes")
	if _, ok := f.profileText(); ok {
		t.Error("a profile was created")
	}
}

func TestImportFolderRefusals(t *testing.T) {
	t.Run("no profile", func(t *testing.T) {
		f := newEditFixture(t)
		other := filepath.Join(f.home, "other")
		if err := os.Mkdir(other, 0o700); err != nil {
			t.Fatal(err)
		}
		f.importSrc = other
		f.use(f.editor(`:`))
		code, msg := f.simple("")
		wantCode(t, code, 125, msg)
		if want := "masen: " + other + " has no masen profile; --import needs a folder that has one\n"; msg != want {
			t.Errorf("stderr = %q, want %q", msg, want)
		}
		f.wantNoProfile()
	})
	t.Run("group-writable profile", func(t *testing.T) {
		f, _ := newFolderFixture(t, "allow:\n  - example.com\n", 0o660)
		f.use(f.editor(`:`))
		code, msg := f.simple("")
		wantCode(t, code, 125, msg)
		wantIn(t, msg, "writable")
		if _, ok := f.profileText(); ok {
			t.Error("a profile was created")
		}
		f.wantNothingCreatedTmp()
	})
	t.Run("missing path", func(t *testing.T) {
		f := newEditFixture(t)
		f.importSrc = filepath.Join(f.home, "missing")
		f.use(f.editor(`:`))
		code, msg := f.simple("")
		wantCode(t, code, 125, msg)
		f.wantNoProfile()
	})
}

// manual/import-edit.md quotes the message for a folder without a profile.
func TestManualQuotesNoProfileFolder(t *testing.T) {
	b, err := os.ReadFile("../../manual/import-edit.md")
	if err != nil {
		t.Fatal(err)
	}
	const want = "masen: /home/you/src/other has no masen profile; --import needs a folder that has one"
	if !strings.Contains(string(b), want) {
		t.Errorf("manual/import-edit.md does not quote %q", want)
	}
}

// manual/import-edit.md quotes the message for a source that does not exist.
func TestManualQuotesMissingSource(t *testing.T) {
	b, err := os.ReadFile("../../manual/import-edit.md")
	if err != nil {
		t.Fatal(err)
	}
	const want = "masen: ~/src/no-such-folder does not exist; --import needs a .yaml.tmpl template file, an https:// URL or a folder that has a profile"
	if !strings.Contains(string(b), want) {
		t.Errorf("manual/import-edit.md does not quote %q", want)
	}
	f := newEditFixture(t)
	f.importSrc = "~/src/no-such-folder"
	f.use(f.editor(`:`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: ~/src/no-such-folder does not exist; --import needs a .yaml.tmpl template file, an https:// URL or a folder that has a profile")
	f.wantNoProfile()
}
