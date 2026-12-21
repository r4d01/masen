//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"github.com/r4d01/masen/internal/profile"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// importRun is editRun with stdin. Stdin has the answers that masen reads.
func importRun(t *testing.T, e *testEnv, dir string, env []string, stdin string, args ...string) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, masenBin, args...)
	cmd.Dir = dir
	cmd.Env = append([]string{"HOME=" + e.Home, "PATH=" + os.Getenv("PATH"), "NO_COLOR=1"}, env...)
	cmd.Stdin = strings.NewReader(stdin)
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

func importStarter(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs("../templates/starter.yaml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// claudeName returns the name of the Claude Code session folder for a path.
// Each rune that is not an ASCII letter or digit becomes "-".
func claudeName(p string) string {
	var b strings.Builder
	for _, r := range p {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return b.String()
}

func TestImportStarter(t *testing.T) {
	e := newEnv(t)
	if err := os.RemoveAll(e.Profile); err != nil {
		t.Fatal(err)
	}
	sd, tmp := t.TempDir(), t.TempDir()
	env := []string{"EDITOR=" + editScript(t, sd, "exit 0"), "TMPDIR=" + tmp}
	starter := importStarter(t)

	r := importRun(t, e, e.Project, env, "y\n", "--import", starter)
	if r.Code != 0 || r.Stdout != "" || !strings.Contains(r.Stderr, "saved "+e.profilePath()) {
		t.Fatalf("import: exit %d, stdout %q, stderr %q", r.Code, r.Stdout, r.Stderr)
	}
	editPerm(t, e.profilePath(), 0o600)
	editPerm(t, e.Profile, 0o700)
	editEmpty(t, tmp)
	saved, err := os.ReadFile(e.profilePath())
	if err != nil {
		t.Fatal(err)
	}
	if first, _, _ := strings.Cut(string(saved), "\n"); first != "# masen profile for "+e.Project {
		t.Errorf("first line %q", first)
	}
	session := filepath.Join(".claude", "projects", claudeName(e.Project))
	// The saved profile keeps its variables. Each run expands them again.
	if !strings.Contains(string(saved), "~/.claude/projects/${masen.ClaudeCodeEscapedWorkingDirectoryPath}: rw") {
		t.Errorf("no session line with its variable in:\n%s", saved)
	}

	// The socket line keeps its variables. Point it at a file that the test can create.
	socket := "/run/user/${masen.UserID}/${masen.WaylandDisplay}"
	if !strings.Contains(string(saved), "\n  "+socket) {
		t.Errorf("no Wayland socket line %s in:\n%s", socket, saved)
	}
	fakeSocket := filepath.Join(e.Home, "wayland-0")
	if err := os.WriteFile(fakeSocket, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// The hidden /usr/bin/xdg-open is a host path that can be absent. Remove it.
	if !strings.Contains(string(saved), "\n  /usr/bin/xdg-open: hide") {
		t.Errorf("no xdg-open line in:\n%s", saved)
	}
	var lines []string
	for _, l := range strings.Split(string(saved), "\n") {
		if strings.HasPrefix(l, "  /usr/bin/xdg-open:") {
			continue
		}
		if strings.HasPrefix(l, "  "+socket) {
			l = "  " + fakeSocket + ": ro"
		}
		lines = append(lines, l)
	}
	saved = []byte(strings.Join(lines, "\n"))
	if err := os.WriteFile(e.profilePath(), saved, 0o600); err != nil {
		t.Fatal(err)
	}

	// The mount paths of the starter exist. The session folder does not exist yet.
	for _, f := range []string{".claude/.credentials.json", ".claude.json", ".claude/settings.json", ".gitconfig", ".local/bin/claude"} {
		p := filepath.Join(e.Home, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{".local/share/claude", ".config/Code", ".vscode/extensions", ".config/gh"} {
		if err := os.MkdirAll(filepath.Join(e.Home, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	d := run(t, e, "true")
	if d.Code != 125 || !strings.Contains(d.Stderr, claudeName(e.Project)) || !strings.Contains(d.Stderr, "masen --edit") {
		t.Errorf("run without the session folder: exit %d, stderr %q", d.Code, d.Stderr)
	}

	needOverlay(t)
	if err := os.MkdirAll(filepath.Join(e.Home, session), 0o700); err != nil {
		t.Fatal(err)
	}
	d = run(t, e, "true")
	if d.Code != 0 {
		t.Fatalf("run: exit %d, stderr %q", d.Code, d.Stderr)
	}
	for _, h := range []string{"api.anthropic.com", "marketplace.visualstudio.com", "github.com", "api.github.com"} {
		if !strings.Contains(d.Stderr, h) {
			t.Errorf("summary lacks %s: %s", h, d.Stderr)
		}
	}

	r = importRun(t, e, e.Project, env, "y\n", "--import", starter)
	if r.Code != 125 || !strings.Contains(r.Stderr, "already exists") {
		t.Errorf("second import: exit %d, stderr %q", r.Code, r.Stderr)
	}
	after, _ := os.ReadFile(e.profilePath())
	if !bytes.Equal(after, saved) {
		t.Errorf("profile changed by the second import")
	}
}

func TestImportDeclined(t *testing.T) {
	e := newEnv(t)
	if err := os.RemoveAll(filepath.Join(e.Home, ".config")); err != nil {
		t.Fatal(err)
	}
	sd, tmp := t.TempDir(), t.TempDir()
	env := []string{"EDITOR=" + editScript(t, sd, "exit 0"), "TMPDIR=" + tmp}
	r := importRun(t, e, e.Project, env, "n\n", "--import", importStarter(t))
	if r.Code != 0 || !strings.Contains(r.Stderr, "no changes") || strings.Contains(r.Stderr, "saved ") {
		t.Errorf("exit %d, stderr %q", r.Code, r.Stderr)
	}
	if _, err := os.Stat(filepath.Join(e.Home, ".config")); !os.IsNotExist(err) {
		t.Errorf("~/.config was created: %v", err)
	}
	editEmpty(t, tmp)
}

func TestImportFromFolder(t *testing.T) {
	e := newEnv(t)
	other := filepath.Join(e.Home, "other")
	if err := os.Mkdir(other, 0o700); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(e.Profile, profile.FileName(other))
	text := "# masen profile for " + other + "\nmounts:\n  ${masen.WorkingDirectory}: rw\n"
	if err := os.WriteFile(src, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(e.profilePath()); err != nil {
		t.Fatal(err)
	}
	sd, tmp := t.TempDir(), t.TempDir()
	env := []string{"EDITOR=" + editScript(t, sd, "exit 0"), "TMPDIR=" + tmp}
	r := importRun(t, e, e.Project, env, "y\n", "--import", other)
	if r.Code != 0 || !strings.Contains(r.Stderr, "saved "+e.profilePath()) {
		t.Fatalf("import: exit %d, stderr %q", r.Code, r.Stderr)
	}
	saved, _ := os.ReadFile(e.profilePath())
	if want := "# masen profile for " + e.Project + "\nmounts:\n  ${masen.WorkingDirectory}: rw\n"; string(saved) != want {
		t.Errorf("saved %q, want %q", saved, want)
	}
}

func TestImportFolderWithoutProfile(t *testing.T) {
	e := newEnv(t)
	other := filepath.Join(e.Home, "empty")
	if err := os.Mkdir(other, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(e.profilePath()); err != nil {
		t.Fatal(err)
	}
	sd, tmp := t.TempDir(), t.TempDir()
	env := []string{"EDITOR=" + editScript(t, sd, "exit 0"), "TMPDIR=" + tmp}
	r := importRun(t, e, e.Project, env, "y\n", "--import", other)
	if r.Code != 125 || !strings.Contains(r.Stderr, other+" has no masen profile") {
		t.Errorf("exit %d, stderr %q", r.Code, r.Stderr)
	}
	if _, err := os.Stat(e.profilePath()); !os.IsNotExist(err) {
		t.Errorf("profile created: %v", err)
	}
}

func TestImportRefusals(t *testing.T) {
	cases := []struct {
		name string
		home bool
		args []string
		want string
	}{
		{"home", true, []string{"--import", "x.yaml.tmpl"}, "masen: does not run in "},
		{"other option", false, []string{"--import", "x.yaml.tmpl", "--mount", "~/x"}, "--import takes no other option"},
		{"http", false, []string{"--import", "http://127.0.0.1:9/x.yaml.tmpl"}, "--import takes a local file or an https:// URL"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			before := listing(t, e.Home)
			sd, tmp := t.TempDir(), t.TempDir()
			env := []string{"EDITOR=" + editScript(t, sd, "exit 0"), "TMPDIR=" + tmp}
			dir := e.Project
			if c.home {
				dir = e.Home
			}
			r := importRun(t, e, dir, env, "y\n", c.args...)
			if r.Code != 125 || !strings.Contains(r.Stderr, c.want) {
				t.Errorf("exit %d, stderr %q", r.Code, r.Stderr)
			}
			sameListing(t, e.Home, before)
			editEmpty(t, tmp)
		})
	}
}

func TestImportInSandbox(t *testing.T) {
	e := newEnv(t)
	tdir := filepath.Join(e.Home, "templates")
	if err := os.Mkdir(tdir, 0o700); err != nil {
		t.Fatal(err)
	}
	tmpl := filepath.Join(tdir, "t.yaml.tmpl")
	if err := os.WriteFile(tmpl, []byte("mounts:\n  ~/templates: ro\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ed := editScript(t, e.Project, "printf 'mounts:\\n  ~/data: ro\\n' > \"$last\"")
	e.writeProfile(t, "env: [EDITOR]\nmounts:\n  ~/templates: ro\n")
	before := listing(t, e.Profile)
	outerBytes, _ := os.ReadFile(e.profilePath())
	prog := `/run/masen/masen --import "$HOME/templates/t.yaml.tmpl"; echo "inner=$?"; cat "$HOME/.config/masen/` + filepath.Base(e.profilePath()) + `" 2>/dev/null; true`
	r := editRun(t, e, e.Project, []string{"EDITOR=" + ed}, "sh", "-c", prog)
	if r.Code != 0 {
		t.Fatalf("outer exit %d, stderr %q", r.Code, r.Stderr)
	}
	if !strings.Contains(r.Stdout, "inner=0") || !strings.Contains(r.Stdout, editYAML) {
		t.Errorf("stdout %q, stderr %q", r.Stdout, r.Stderr)
	}
	editHostUnchanged(t, e, before, outerBytes)
}
