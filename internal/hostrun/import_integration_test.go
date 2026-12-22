//go:build integration

package hostrun

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/r4d01/masen/internal/project"

	"github.com/r4d01/masen/internal/source"
)

const importTemplate = "mounts:\n  ${masen.WorkingDirectory}: rw\n  ~/.claude/projects/${masen.ClaudeCodeEscapedWorkingDirectoryPath}: rw\nallow:\n  - example.com\n"

// importFixture is a fixture with a working directory, no project file and a local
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
	return "# masen project file for " + f.proj + "\n" + importTemplate
}

func (f *editFixture) wantNoProject() {
	f.t.Helper()
	if _, ok := f.projectText(); ok {
		f.t.Error("a project file was created")
	}
	if _, err := os.Stat(filepath.Join(f.home, ".config")); err == nil {
		f.t.Error("the home directory got a .config")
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
		wantIn(t, msg, "saved "+f.projectPath)
		seen, _ := os.ReadFile(f.rec + ".seen")
		if string(seen) != f.importedText() {
			t.Errorf("editor saw %q, want %q", seen, f.importedText())
		}
		got, _ := f.projectText()
		if got != f.importedText()+"# edited\n" {
			t.Errorf("project file = %q", got)
		}
		for path, mode := range map[string]os.FileMode{
			f.projectPath:                             0o600,
			filepath.Dir(f.projectPath):               0o700,
			filepath.Dir(filepath.Dir(f.projectPath)): 0o700,
		} {
			st, err := os.Stat(path)
			if err != nil || st.Mode().Perm() != mode {
				t.Errorf("%s: %v, %v; want %v", path, st, err, mode)
			}
		}
		f.wantNothingCreatedTmp()
	}
}

const importPrompt = "Imported project file has not been modified. Do you want to use it anyway? [y/N] "

func TestImportUnchangedYesSaves(t *testing.T) {
	for _, answer := range []string{"y\n", "YES\n"} {
		f := newImportFixture(t, importTemplate)
		f.use(f.editor(`:`))
		code, msg := f.simple(answer)
		wantCode(t, code, 0, msg)
		wantIn(t, msg, importPrompt, "saved "+f.projectPath)
		if got, _ := f.projectText(); got != f.importedText() {
			t.Errorf("project file = %q", got)
		}
	}
}

func TestImportUnchangedAnythingElseSavesNothing(t *testing.T) {
	for _, answer := range []string{"n\n", "\n", "", "yep\n"} {
		f := newImportFixture(t, importTemplate)
		f.use(f.editor(`:`))
		code, msg := f.simple(answer)
		wantCode(t, code, 0, msg)
		wantIn(t, msg, importPrompt, "masen: no changes, "+f.projectPath+" not saved")
		f.wantNoProject()
	}
}

func TestImportSignalAtQuestion(t *testing.T) {
	f := newImportFixture(t, importTemplate)
	f.use(f.editor(`:`))
	code, out := f.signalAtPrompt(importPrompt, syscall.SIGINT)
	wantCode(t, code, 125, out)
	wantIn(t, out, "masen: received "+unix.SignalName(syscall.SIGINT)+"; "+f.projectPath+" not changed")
	f.wantNoProject()
}

// An invalid imported text is saved as it is, and the first error is printed.
func TestImportInvalidTextIsSaved(t *testing.T) {
	f := newImportFixture(t, importTemplate)
	f.use(f.editor(`echo 'bogus: 1' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: "+f.projectPath+": ")
	if !strings.HasSuffix(msg, "; saved\n") {
		t.Errorf("stderr = %q", msg)
	}
	if got, _ := f.projectText(); got != "bogus: 1\n" {
		t.Errorf("project file = %q", got)
	}
}

// An entrypoint command without a program is rejected with its line, and the
// text is saved.
func TestImportInvalidEntrypointCommand(t *testing.T) {
	f := newImportFixture(t, importTemplate)
	f.use(f.editor(`printf 'entrypoints:\n  - name: a\n    command: [""]\n' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: "+f.projectPath+": line 3: entrypoint command needs a program name as its first element; saved")
}

func TestImportExistingProject(t *testing.T) {
	for _, text := range []string{goodText, badText} {
		f := newImportFixture(t, importTemplate)
		f.readSource = nil // the test fails when this is called
		f.existing(text)
		f.use(f.editor(`:`))
		code, msg := f.simple("y\n")
		wantCode(t, code, 125, msg)
		want := "masen: " + f.projectPath + " already exists; edit it with masen --edit, or remove it to import again\n"
		if msg != want {
			t.Errorf("stderr = %q, want %q", msg, want)
		}
		if got, _ := f.projectText(); got != text {
			t.Errorf("project file = %q", got)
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
		notTemplate:            "masen: " + notTemplate + " is not a project file template: --import takes a .yaml.tmpl file\n",
	} {
		f := newImportFixture(t, importTemplate)
		f.importSrc = src
		f.readSource = nil
		code, msg := f.simple("")
		wantCode(t, code, 125, msg)
		if msg != want {
			t.Errorf("stderr = %q, want %q", msg, want)
		}
		f.wantNoProject()
	}
}

func TestImportRefusedProjectDir(t *testing.T) {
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
	directory := filepath.Join(dir, "d.yaml.tmpl")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{filepath.Join(dir, "missing.yaml.tmpl"), directory, fifo} {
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
		wantIn(t, msg, "masen: cannot read "+src+": ", "; "+f.projectPath+" not created\n")
		if len(f.calls()) != 0 {
			t.Error("editor started")
		}
		f.wantNoProject()
	}
}

// An unknown variable is not an import error. The text is saved as it is
// written, and the check names the project file, the line and the variable.
func TestImportUnknownVariableIsSaved(t *testing.T) {
	f := newImportFixture(t, "mounts:\n  a: ro\n  ${masen.Foo}: ro\n")
	f.use(f.editor(`:`))
	code, msg := f.simple("y\n")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: "+f.projectPath+": line 4: unknown variable ${masen.Foo}. Use one of: ", "; saved\n")
	if got, _ := f.projectText(); got != "# masen project file for "+f.proj+"\nmounts:\n  a: ro\n  ${masen.Foo}: ro\n" {
		t.Errorf("project file = %q", got)
	}
}

// A directory with '#', ':' or a quote keeps working. The saved text holds the
// variable, and the check expands it after the YAML decode.
func TestImportDirWithYAMLCharacters(t *testing.T) {
	f := newImportFixture(t, "mounts:\n  ${masen.WorkingDirectory}: rw\n")
	dir := filepath.Join(f.home, `a#b:c"d`)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	f.proj = dir
	f.projectPath = filepath.Join(f.home, ".config", "masen", project.FileName(dir))
	f.use(f.editor(`:`))
	code, msg := f.simple("y\n")
	wantCode(t, code, 0, msg)
	if got, _ := f.projectText(); got != "# masen project file for "+dir+"\nmounts:\n  ${masen.WorkingDirectory}: rw\n" {
		t.Errorf("project file = %q", got)
	}
}

func TestImportFromURL(t *testing.T) {
	f := newImportFixture(t, "")
	f.importSrc = "https://user:PASSWORD@example.test/t.yaml.tmpl?token=SECRET&raw=1#FRAG"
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
	if got, _ := f.projectText(); got != f.importedText() {
		t.Errorf("project file = %q", got)
	}
}

// The error of a failed download names the host and the path, and omits the
// user information, the query and the fragment. The server still gets the query.
func TestImportURLErrorOmitsSecrets(t *testing.T) {
	var query string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		http.NotFound(w, r)
	}))
	defer srv.Close()
	f := newImportFixture(t, "")
	f.readSource = source.Reader{Transport: srv.Client().Transport}.Read
	f.importSrc = strings.Replace(srv.URL, "https://", "https://user:PASSWORD@", 1) + "/t.yaml.tmpl?token=SECRET&raw=1#FRAG"
	f.use(f.editor(`:`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: cannot read "+srv.URL+"/t.yaml.tmpl: HTTP 404 Not Found; ")
	for _, secret := range []string{"user", "PASSWORD", "SECRET", "FRAG", "raw"} {
		if strings.Contains(msg, secret) {
			t.Errorf("stderr has %q: %q", secret, msg)
		}
	}
	if !strings.Contains(query, "raw=1") || !strings.Contains(query, "token=SECRET") {
		t.Errorf("server query = %q", query)
	}
}

func TestImportConflictKeepsCopy(t *testing.T) {
	f := newImportFixture(t, importTemplate)
	f.use(f.editor(`umask 077
echo "# mine" >> "$f"
mkdir -p "$(dirname "$PROJECT_FILE")" && printf '%s' 'allow:
  - theirs.example
' > "$PROJECT_FILE" && chmod 600 "$PROJECT_FILE"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	ents := f.tmpEntries()
	if len(ents) != 1 {
		t.Fatalf("TMPDIR = %v; stderr %q", ents, msg)
	}
	copyPath := filepath.Join(f.tmp, ents[0], filepath.Base(f.projectPath))
	wantIn(t, msg, "masen: "+f.projectPath+" changed while you were editing; your text is in "+copyPath)
	if got, _ := f.projectText(); got != "allow:\n  - theirs.example\n" {
		t.Errorf("project file = %q", got)
	}
	if b, _ := os.ReadFile(copyPath); !strings.HasSuffix(string(b), "# mine\n") {
		t.Errorf("copy = %q", b)
	}
}

// A project inside the config directory is rejected before the template is
// read. No file is written.
func TestImportRefusedWorkDirInConfigDir(t *testing.T) {
	f := newImportFixture(t, importTemplate)
	f.readSource = nil // the test fails when the template is read
	f.proj = filepath.Join(f.home, ".config", "masen", "sub")
	if err := os.MkdirAll(f.proj, 0o700); err != nil {
		t.Fatal(err)
	}
	f.projectPath = filepath.Join(f.home, ".config", "masen", project.FileName(f.proj))
	f.use(f.editor(`:`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	cfg := filepath.Join(f.home, ".config", "masen")
	want := "masen: " + f.proj + ": the working directory overlaps the config directory " + cfg +
		". Fix: run masen from a directory that doesn't contain or lie inside " + cfg + "\n"
	if msg != want {
		t.Errorf("stderr = %q, want %q", msg, want)
	}
	if _, ok := f.projectText(); ok {
		t.Error("a project file was created")
	}
	if len(f.calls()) != 0 {
		t.Error("editor started")
	}
	f.wantNothingCreatedTmp()
}

func TestImportSaveErrorKeepsDraft(t *testing.T) {
	f := newImportFixture(t, importTemplate)
	f.use(f.editor(`printf 'allow: [new.example]\n' > "$f"`))
	f.save = func(string, project.Original, []byte) error { return errors.New("disk full") }
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	if _, err := os.Stat(f.projectPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("project file stat error = %v, want not exist", err)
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
	want := importPrompt + "\nmasen: " + f.projectPath + ": env name \"HOME\" is set by masen itself and can't be listed in the project file; saved\n"
	if msg != want {
		t.Errorf("stderr = %q, want %q", msg, want)
	}
}

// Two sources that conflict in one entrypoint are saved, and the next run names
// both sources.
func TestImportKeepsEntrypointConflict(t *testing.T) {
	const text = "mounts:\n  .: ro\nprofiles:\n  - name: wide\n    mounts:\n      .: rw\nentrypoints:\n  - name: go\n    command: ['true']\n    use: [wide]\n"
	f := newImportFixture(t, text)
	f.use(f.editor(`:`))
	code, msg := f.simple("y\n")
	wantCode(t, code, 125, msg)
	line := "masen: " + f.projectPath + `: entrypoint go: mount "." (top level, ro) and "." (profile wide, rw) both resolve to ` + f.proj + " with different modes; use one mode"
	if want := importPrompt + "\n" + line + "; saved\n"; msg != want {
		t.Errorf("stderr = %q, want %q", msg, want)
	}
	if got, _ := f.projectText(); got != "# masen project file for "+f.proj+"\n"+text {
		t.Errorf("project file = %q", got)
	}
}

// newDirFixture is a fixture whose import source is a second project
// directory. The directory has a project file with the given text and mode.
func newDirFixture(t *testing.T, text string, mode os.FileMode) (f *editFixture, other string) {
	t.Helper()
	f = newEditFixture(t)
	other = filepath.Join(f.home, "other")
	if err := os.Mkdir(other, 0o700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(f.home, ".config", "masen", project.FileName(other))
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
	f.readSource = nil // a directory is not read as a template
	return f, other
}

func TestImportFromDir(t *testing.T) {
	f, other := newDirFixture(t, "# masen project file for /somewhere\nmounts:\n  ${masen.WorkingDirectory}: rw\n", 0o600)
	f.use(f.editor(`:`))
	code, msg := f.simple("y\n")
	wantCode(t, code, 0, msg)
	want := "# masen project file for " + f.proj + "\nmounts:\n  ${masen.WorkingDirectory}: rw\n"
	if got, _ := f.projectText(); got != want {
		t.Errorf("project file = %q, want %q (source %s)", got, want, other)
	}
}

func TestImportFromDirDeclined(t *testing.T) {
	f, _ := newDirFixture(t, "allow:\n  - example.com\n", 0o600)
	f.use(f.editor(`:`))
	code, msg := f.simple("n\n")
	wantCode(t, code, 0, msg)
	wantIn(t, msg, "no changes")
	if _, ok := f.projectText(); ok {
		t.Error("a project file was created")
	}
}

func TestImportDirRefusals(t *testing.T) {
	t.Run("no project file", func(t *testing.T) {
		f := newEditFixture(t)
		other := filepath.Join(f.home, "other")
		if err := os.Mkdir(other, 0o700); err != nil {
			t.Fatal(err)
		}
		f.importSrc = other
		f.use(f.editor(`:`))
		code, msg := f.simple("")
		wantCode(t, code, 125, msg)
		if want := "masen: " + other + " has no masen project file; --import needs a directory that has one\n"; msg != want {
			t.Errorf("stderr = %q, want %q", msg, want)
		}
		f.wantNoProject()
	})
	t.Run("group-writable project file", func(t *testing.T) {
		f, _ := newDirFixture(t, "allow:\n  - example.com\n", 0o660)
		f.use(f.editor(`:`))
		code, msg := f.simple("")
		wantCode(t, code, 125, msg)
		wantIn(t, msg, "writable")
		if _, ok := f.projectText(); ok {
			t.Error("a project file was created")
		}
		f.wantNothingCreatedTmp()
	})
	t.Run("missing path", func(t *testing.T) {
		f := newEditFixture(t)
		f.importSrc = filepath.Join(f.home, "missing")
		f.use(f.editor(`:`))
		code, msg := f.simple("")
		wantCode(t, code, 125, msg)
		f.wantNoProject()
	})
}

// manual/import-edit.md quotes the message for a directory without a project file.
func TestManualQuotesNoProjectDir(t *testing.T) {
	b, err := os.ReadFile("../../manual/import-edit.md")
	if err != nil {
		t.Fatal(err)
	}
	const want = "masen: /home/you/src/other has no masen project file; --import needs a directory that has one"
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
	const want = "masen: ~/src/no-such-directory does not exist; --import needs a .yaml.tmpl template file, an https:// URL or a directory that has a project file"
	if !strings.Contains(string(b), want) {
		t.Errorf("manual/import-edit.md does not quote %q", want)
	}
	f := newEditFixture(t)
	f.importSrc = "~/src/no-such-directory"
	f.use(f.editor(`:`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: ~/src/no-such-directory does not exist; --import needs a .yaml.tmpl template file, an https:// URL or a directory that has a project file")
	f.wantNoProject()
}

func TestImportUnreadableCopyIsKept(t *testing.T) {
	skipAsRoot(t)
	f := newImportFixture(t, importTemplate)
	f.use(f.editor(`printf 'allow: [new.example]\n' > "$f"; chmod 000 "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	if _, ok := f.projectText(); ok {
		t.Error("a project file was created")
	}
	draft := restoreKeptDraft(t, f)
	wantIn(t, msg, "masen: cannot read the editing copy: open "+draft+": permission denied; not saved, your text is in "+draft+"\n")
	wantKeptDraft(t, f, msg, "allow: [new.example]\n")
}

// A source that is not a directory and not a template gets the template
// message of the source check. A path that os.Stat cannot read is not a missing
// path, so it gets the cause of the os.Stat error.
func TestImportSourceRefusals(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(plain, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o700); err != nil {
		t.Fatal(err)
	}
	hidden := filepath.Join(locked, "d")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o700) })
	tests := []struct{ name, src, want string }{
		{"local file", plain, plain + " is not a project file template: --import takes a .yaml.tmpl file"},
		{"http URL", "http://example.com/a.yaml.tmpl", "--import takes a local file or an https:// URL, not http://example.com/a.yaml.tmpl"},
		{"https URL, not a template", "https://example.com/a.txt", "https://example.com/a.txt is not a project file template: --import takes a .yaml.tmpl file"},
		{"unreadable path", hidden, "stat " + hidden + ": permission denied"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.name == "unreadable path" {
				if _, err := os.Stat(hidden); !errors.Is(err, os.ErrPermission) {
					t.Skip("os.Stat can read the path (running as root?)")
				}
			}
			f := newEditFixture(t)
			f.importSrc = tt.src
			f.use(f.editor(`:`))
			code, msg := f.simple("")
			wantCode(t, code, 125, msg)
			if want := "masen: " + tt.want + "\n"; msg != want {
				t.Errorf("stderr = %q, want %q", msg, want)
			}
			if len(f.calls()) != 0 {
				t.Error("the editor started")
			}
			f.wantNoProject()
		})
	}
}

// manual/import-edit.md quotes the message for a redirect that is not a URL.
func TestManualQuotesBadRedirect(t *testing.T) {
	b, err := os.ReadFile("../../manual/import-edit.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "`the server sent a redirect with an invalid URL`") {
		t.Error("manual/import-edit.md does not quote the bad redirect message")
	}
}
