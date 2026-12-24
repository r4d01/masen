//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/r4d01/masen/internal/project"
)

// networkHosts returns the host of each row in the Network section of a summary.
func networkHosts(summary string) []string {
	var hosts []string
	inSection := false
	for _, line := range strings.Split(summary, "\n") {
		switch {
		case line == "Network:":
			inSection = true
		case inSection && !strings.HasPrefix(line, " "):
			return hosts
		case inSection:
			if fields := strings.Fields(line); len(fields) > 0 {
				hosts = append(hosts, fields[0])
			}
		}
	}
	return hosts
}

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

// claudeName returns the name of the Claude Code session directory for a path.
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
	if err := os.RemoveAll(e.ConfigDir); err != nil {
		t.Fatal(err)
	}
	sd, tmp := t.TempDir(), t.TempDir()
	env := []string{"EDITOR=" + editScript(t, sd, "exit 0"), "TMPDIR=" + tmp}
	starter := importStarter(t)

	r := importRun(t, e, e.WorkDir, env, "y\n", "--import", starter)
	if r.Code != 0 || r.Stdout != "" || !strings.Contains(r.Stderr, "saved "+e.projectPath()) {
		t.Fatalf("import: exit %d, stdout %q, stderr %q", r.Code, r.Stdout, r.Stderr)
	}
	editPerm(t, e.projectPath(), 0o600)
	editPerm(t, e.ConfigDir, 0o700)
	editEmpty(t, tmp)
	saved, err := os.ReadFile(e.projectPath())
	if err != nil {
		t.Fatal(err)
	}
	if first, _, _ := strings.Cut(string(saved), "\n"); first != "# masen project file for "+e.WorkDir {
		t.Errorf("first line %q", first)
	}
	session := filepath.Join(".claude", "projects", claudeName(e.WorkDir))
	// The saved project file keeps its variables. Each run expands them again.
	if !strings.Contains(string(saved), "      ~/.claude/projects/${masen.ClaudeCodeEscapedWorkingDirectoryPath}/: rw") {
		t.Errorf("no session line with its variable in:\n%s", saved)
	}

	// The socket line keeps its variables. Point it at a file that the test can create.
	socket := "/run/user/${masen.UserID}/${masen.WaylandDisplay}"
	if !strings.Contains(string(saved), "\n      "+socket) {
		t.Errorf("no Wayland socket line %s in:\n%s", socket, saved)
	}
	fakeSocket := filepath.Join(e.Home, "wayland-0")
	if err := os.WriteFile(fakeSocket, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// The hidden /usr/bin/xdg-open is a host path that can be absent. Remove it.
	if !strings.Contains(string(saved), "\n      /usr/bin/xdg-open: hide") {
		t.Errorf("no xdg-open line in:\n%s", saved)
	}
	var lines []string
	for _, l := range strings.Split(string(saved), "\n") {
		if strings.HasPrefix(l, "      /usr/bin/xdg-open:") {
			continue
		}
		if strings.HasPrefix(l, "      "+socket) {
			l = "      " + fakeSocket + ": ro"
		}
		lines = append(lines, l)
	}
	saved = []byte(strings.Join(lines, "\n"))
	if err := os.WriteFile(e.projectPath(), saved, 0o600); err != nil {
		t.Fatal(err)
	}

	// The mount paths of the starter exist. The session directory does not exist yet.
	for _, f := range []string{".claude/.credentials.json", ".claude.json", ".claude/settings.json", ".gitconfig", ".local/bin/claude"} {
		p := filepath.Join(e.Home, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{".local/share/claude", ".config/Code", ".vscode/extensions"} {
		if err := os.MkdirAll(filepath.Join(e.Home, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	d := run(t, e, "--inspect", "--entrypoint", "claude")
	if d.Code != 125 || !strings.Contains(d.Stderr, claudeName(e.WorkDir)) || !strings.Contains(d.Stderr, "profile claude") || !strings.Contains(d.Stderr, "Create the directory") {
		t.Errorf("run without the session directory: exit %d, stderr %q", d.Code, d.Stderr)
	}

	if err := os.MkdirAll(filepath.Join(e.Home, session), 0o700); err != nil {
		t.Fatal(err)
	}
	// Each entrypoint shows its own hosts, and its own login or socket and not that of the other.
	hosts := map[string][]string{
		"claude": {"api.anthropic.com", "github.com"},
		"vscode": {"marketplace.visualstudio.com", "github.com"},
	}
	own := map[string]string{
		"claude": ".claude/.credentials.json",
		"vscode": fakeSocket,
	}
	for name, want := range hosts {
		d = run(t, e, "--inspect", "--entrypoint", name)
		if d.Code != 0 {
			t.Fatalf("inspect %s: exit %d, stderr %q", name, d.Code, d.Stderr)
		}
		got := networkHosts(d.Stderr)
		for _, h := range want {
			if !slices.Contains(got, h) {
				t.Errorf("summary of %s lacks the host %s: %s", name, h, d.Stderr)
			}
		}
		if has := slices.Contains(got, "api.anthropic.com"); has != (name == "claude") {
			t.Errorf("summary of %s: shows api.anthropic.com = %v, want %v:\n%s", name, has, name == "claude", d.Stderr)
		}
		for owner, text := range own {
			if has := strings.Contains(d.Stderr, text); has != (owner == name) {
				t.Errorf("summary of %s: shows %q = %v, want %v:\n%s", name, text, has, owner == name, d.Stderr)
			}
		}
	}

	r = importRun(t, e, e.WorkDir, env, "y\n", "--import", starter)
	if r.Code != 125 || !strings.Contains(r.Stderr, "already exists") {
		t.Errorf("second import: exit %d, stderr %q", r.Code, r.Stderr)
	}
	after, _ := os.ReadFile(e.projectPath())
	if !bytes.Equal(after, saved) {
		t.Errorf("project file changed by the second import")
	}
}

func TestImportDeclined(t *testing.T) {
	e := newEnv(t)
	if err := os.RemoveAll(filepath.Join(e.Home, ".config")); err != nil {
		t.Fatal(err)
	}
	sd, tmp := t.TempDir(), t.TempDir()
	env := []string{"EDITOR=" + editScript(t, sd, "exit 0"), "TMPDIR=" + tmp}
	r := importRun(t, e, e.WorkDir, env, "n\n", "--import", importStarter(t))
	if r.Code != 0 || !strings.Contains(r.Stderr, "no changes") || strings.Contains(r.Stderr, "saved ") {
		t.Errorf("exit %d, stderr %q", r.Code, r.Stderr)
	}
	if _, err := os.Stat(filepath.Join(e.Home, ".config")); !os.IsNotExist(err) {
		t.Errorf("~/.config was created: %v", err)
	}
	editEmpty(t, tmp)
}

func TestImportFromDir(t *testing.T) {
	e := newEnv(t)
	other := filepath.Join(e.Home, "other")
	if err := os.Mkdir(other, 0o700); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(e.ConfigDir, project.FileName(other))
	text := "# masen project file for " + other + "\nmounts:\n  ${masen.WorkingDirectory}: rw\n"
	if err := os.WriteFile(src, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(e.projectPath()); err != nil {
		t.Fatal(err)
	}
	sd, tmp := t.TempDir(), t.TempDir()
	env := []string{"EDITOR=" + editScript(t, sd, "exit 0"), "TMPDIR=" + tmp}
	r := importRun(t, e, e.WorkDir, env, "y\n", "--import", other)
	if r.Code != 0 || !strings.Contains(r.Stderr, "saved "+e.projectPath()) {
		t.Fatalf("import: exit %d, stderr %q", r.Code, r.Stderr)
	}
	saved, _ := os.ReadFile(e.projectPath())
	if want := "# masen project file for " + e.WorkDir + "\nmounts:\n  ${masen.WorkingDirectory}: rw\n"; string(saved) != want {
		t.Errorf("saved %q, want %q", saved, want)
	}
}

// writeProjectOf writes the project file of the directory dir with mode 0600.
func (e *testEnv) writeProjectOf(t *testing.T, dir, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(e.ConfigDir, project.FileName(dir)), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// importAccepted imports src into dir, accepts the text as it is and returns the
// result of masen.
func importAccepted(t *testing.T, e *testEnv, dir, src string) result {
	t.Helper()
	sd, tmp := t.TempDir(), t.TempDir()
	env := []string{"EDITOR=" + editScript(t, sd, "exit 0"), "TMPDIR=" + tmp}
	return importRun(t, e, dir, env, "y\n", "--import", src)
}

func TestImportFromDirCROnly(t *testing.T) {
	e := newEnv(t)
	other := filepath.Join(e.Home, "other")
	if err := os.Mkdir(other, 0o700); err != nil {
		t.Fatal(err)
	}
	e.writeProjectOf(t, other, "# masen project file for "+other+"\rmounts: {\".\": ro}\rentrypoints:\r  - name: hello\r    command: [echo, hi]\r")
	if err := os.RemoveAll(e.projectPath()); err != nil {
		t.Fatal(err)
	}
	if r := importAccepted(t, e, e.WorkDir, other); r.Code != 0 {
		t.Fatalf("import: exit %d, stderr %q", r.Code, r.Stderr)
	}
	r := run(t, e, "--inspect")
	if r.Code != 0 || !strings.Contains(r.Stderr, "Working directory ro ") || !strings.Contains(r.Stderr, "  hello  top level only") {
		t.Errorf("exit %d, stderr %q", r.Code, r.Stderr)
	}
}

func TestImportFromDirThroughLink(t *testing.T) {
	e := newEnv(t)
	mk := func(name string) string {
		d := filepath.Join(e.Home, name)
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
		return d
	}
	left, right, dest := mk("left"), mk("right"), mk("dest")
	mk("right/sub")
	if err := os.Symlink("../right/sub", filepath.Join(left, "link")); err != nil {
		t.Fatal(err)
	}
	e.writeProjectOf(t, left, "mounts: {\".\": rw}\nentrypoints:\n  - name: left\n    command: [echo]\n")
	e.writeProjectOf(t, right, "mounts: {\".\": ro}\nentrypoints:\n  - name: right\n    command: [echo]\n")
	if err := os.Symlink(dest, filepath.Join(e.Home, "destlink")); err != nil {
		t.Fatal(err)
	}
	// The second case starts in a working directory that a link reaches.
	for _, c := range []struct{ name, dir, src string }{
		{"relative", dest, "../left/link/.."},
		{"absolute", dest, filepath.Join(left, "link") + "/.."},
		{"relative through a link", filepath.Join(e.Home, "destlink"), "../left/link/.."},
	} {
		t.Run(c.name, func(t *testing.T) {
			e.ConfigDir = filepath.Join(e.Home, ".config", "masen")
			_ = os.Remove(filepath.Join(e.ConfigDir, project.FileName(dest)))
			if r := importAccepted(t, e, c.dir, c.src); r.Code != 0 {
				t.Fatalf("import: exit %d, stderr %q", r.Code, r.Stderr)
			}
			e.WorkDir = dest
			r := run(t, e, "--inspect")
			if r.Code != 0 || !strings.Contains(r.Stderr, "Working directory ro ") || !strings.Contains(r.Stderr, "  right  top level only") || strings.Contains(r.Stderr, "left") {
				t.Errorf("exit %d, stderr %q", r.Code, r.Stderr)
			}
		})
	}
}

func TestImportLineSeparatorInDirectory(t *testing.T) {
	for _, sep := range []string{"\u2028", "\u2029"} {
		e := newEnv(t)
		dir := filepath.Join(e.Home, "a"+sep+"b")
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		before := listing(t, e.ConfigDir)
		r := importAccepted(t, e, dir, importStarter(t))
		escaped := strings.ReplaceAll(dir, sep, fmt.Sprintf("\\u{%X}", []rune(sep)[0]))
		want := "masen: --import does not work in " + escaped + ": its path contains a control character or a line separator; rename the directory\n"
		if r.Code != 125 || r.Stderr != want {
			t.Errorf("%q: exit %d, stderr %q", sep, r.Code, r.Stderr)
		}
		sameListing(t, e.ConfigDir, before)
	}
}

func TestImportDirWithoutProject(t *testing.T) {
	e := newEnv(t)
	other := filepath.Join(e.Home, "empty")
	if err := os.Mkdir(other, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(e.projectPath()); err != nil {
		t.Fatal(err)
	}
	sd, tmp := t.TempDir(), t.TempDir()
	env := []string{"EDITOR=" + editScript(t, sd, "exit 0"), "TMPDIR=" + tmp}
	r := importRun(t, e, e.WorkDir, env, "y\n", "--import", other)
	if r.Code != 125 || !strings.Contains(r.Stderr, other+" has no masen project file") {
		t.Errorf("exit %d, stderr %q", r.Code, r.Stderr)
	}
	if _, err := os.Stat(e.projectPath()); !os.IsNotExist(err) {
		t.Errorf("project file created: %v", err)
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
		{"other option", false, []string{"--import", "x.yaml.tmpl", "--mount", "~/x"}, "--import takes no other option except --workdir"},
		{"http", false, []string{"--import", "http://127.0.0.1:9/x.yaml.tmpl"}, "--import takes a local file or an https:// URL"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			before := listing(t, e.Home)
			sd, tmp := t.TempDir(), t.TempDir()
			env := []string{"EDITOR=" + editScript(t, sd, "exit 0"), "TMPDIR=" + tmp}
			dir := e.WorkDir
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
	ed := editScript(t, e.WorkDir, "printf 'mounts:\\n  ~/data: ro\\n' > \"$last\"")
	e.writeProject(t, "env: [EDITOR]\nmounts:\n  ~/templates: ro\n")
	before := listing(t, e.ConfigDir)
	outerBytes, _ := os.ReadFile(e.projectPath())
	prog := `/run/masen/masen --import "$HOME/templates/t.yaml.tmpl"; echo "inner=$?"; cat "$HOME/.config/masen/` + filepath.Base(e.projectPath()) + `" 2>/dev/null; true`
	r := editRun(t, e, e.WorkDir, []string{"EDITOR=" + ed}, "sh", "-c", prog)
	if r.Code != 0 {
		t.Fatalf("outer exit %d, stderr %q", r.Code, r.Stderr)
	}
	if !strings.Contains(r.Stdout, "inner=0") || !strings.Contains(r.Stdout, editYAML) {
		t.Errorf("stdout %q, stderr %q", r.Stdout, r.Stderr)
	}
	editHostUnchanged(t, e, before, outerBytes)
}

// importRefusedBeforeEditor imports src in dir with an editor that leaves a
// marker file. The import must exit 125 with the message, start no editor and
// create no file.
func importRefusedBeforeEditor(t *testing.T, e *testEnv, dir, src, message string) {
	t.Helper()
	before := listing(t, e.Home)
	sd, tmp, marks := t.TempDir(), t.TempDir(), t.TempDir()
	marker := filepath.Join(marks, "editor-started")
	env := []string{"EDITOR=" + editScript(t, sd, "touch "+marker), "TMPDIR=" + tmp}
	r := importRun(t, e, dir, env, "y\n", "--import", src)
	if r.Code != 125 || r.Stderr != "masen: "+message+"\n" {
		t.Errorf("exit %d, stderr %q", r.Code, r.Stderr)
	}
	editEmpty(t, marks)
	editEmpty(t, tmp)
	sameListing(t, e.Home, before)
}

func TestImportRefusesUTF16(t *testing.T) {
	const message = "--import needs UTF-8 text. Convert the UTF-16 source first"
	for name, text := range map[string]string{
		"little endian": "\xff\xfea\x00:\x00 \x001\x00\n\x00",
		"big endian":    "\xfe\xff\x00a\x00:\x00 \x001\x00\n",
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			src := filepath.Join(t.TempDir(), "utf16.yaml.tmpl")
			if err := os.WriteFile(src, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
			importRefusedBeforeEditor(t, e, e.WorkDir, src, message)
		})
	}
}

func TestImportRefusesNonUTF8Directory(t *testing.T) {
	e := newEnv(t)
	dir := filepath.Join(e.Home, "a\xffb")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	importRefusedBeforeEditor(t, e, dir, importStarter(t), "--import needs a UTF-8 working directory path")
}

func TestManualQuotesEncodingRefusals(t *testing.T) {
	b, err := os.ReadFile("../manual/import-edit.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"masen: --import needs UTF-8 text. Convert the UTF-16 source first",
		"masen: --import needs a UTF-8 working directory path",
		"UTF-8 byte order mark",
	} {
		if !strings.Contains(string(b), want) {
			t.Errorf("manual/import-edit.md does not quote %q", want)
		}
	}
}
