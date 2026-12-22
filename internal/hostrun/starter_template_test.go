package hostrun

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/r4d01/masen/internal/project"
	"github.com/r4d01/masen/internal/spec"
)

const (
	starterPath = "../../templates/starter.yaml.tmpl"
	testHome    = "/home/you"
)

var starterDirs = []string{
	"/home/you/src/myproject",
	"/home/you/my project",
	"/home/you/a_b",
	"/home/you/a.b",
	"/home/you/c#-tools",
	"/home/you/ünï-プロジェクト",
}

func readStarter(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.FromSlash(starterPath))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// importStarter imports the starter template for directory and returns the text.
func importStarter(t *testing.T, directory string) string {
	t.Helper()
	text, err := project.ImportText(readStarter(t), directory)
	if err != nil {
		t.Fatalf("import for %s: %v", directory, err)
	}
	return string(text)
}

// parseChecked decodes text with project.Parse and checks the result as a run
// does, with prepareProject. It is the one shared check of the template and
// documentation tests.
func parseChecked(t *testing.T, text, directory string) project.File {
	t.Helper()
	p, err := project.Parse([]byte(text), project.Variables{WorkingDir: directory, UserID: 1000})
	if err != nil {
		t.Fatalf("Parse: %v\n%s", err, text)
	}
	if _, err := prepareProject(p, testHome, directory); err != nil {
		t.Fatalf("prepareProject: %v\n%s", err, text)
	}
	return p
}

var nonAlphanumeric = regexp.MustCompile(`[^A-Za-z0-9]`)

// claudeName returns the name of the Claude Code session directory of a path:
// each character that is not an ASCII letter or digit becomes "-".
func claudeName(path string) string {
	return nonAlphanumeric.ReplaceAllString(path, "-")
}

// grantedPaths returns the mount paths that the entrypoint gets, as the
// prepared project merges them.
func grantedPaths(t *testing.T, f project.File, directory, name string) []string {
	t.Helper()
	if !slices.ContainsFunc(f.Entrypoints, func(e project.Entrypoint) bool { return e.Name == name }) {
		t.Fatalf("no entrypoint %s", name)
	}
	prepared, err := prepareProject(f, testHome, directory)
	if err != nil {
		t.Fatalf("prepareProject: %v", err)
	}
	var paths []string
	for _, m := range prepared.forEntrypoint(name).Mounts {
		paths = append(paths, m.Dest)
	}
	return paths
}

func TestStarterTemplateImports(t *testing.T) {
	for _, directory := range starterDirs {
		t.Run(directory, func(t *testing.T) {
			text := importStarter(t, directory)
			if !strings.HasPrefix(text, "# masen project file for "+directory+"\n") {
				t.Errorf("first line is not the directory line:\n%s", text)
			}
			p := parseChecked(t, text, directory)
			want := "~/.claude/projects/" + claudeName(directory) + "/"
			i := slices.IndexFunc(p.Profiles, func(q project.Profile) bool { return q.Name == "claude" })
			if i < 0 {
				t.Fatal("no profile claude")
			}
			claude := p.Profiles[i]
			if !slices.ContainsFunc(claude.Mounts, func(m spec.MountEntry) bool { return m.Path == want && m.Mode == spec.ModeRW }) {
				t.Errorf("no rw mount %s in %v", want, claude.Mounts)
			}
		})
	}
}

func TestStarterTemplateRules(t *testing.T) {
	raw := string(readStarter(t))
	for _, v := range []string{"ClaudeCodeEscapedWorkingDirectoryPath", "UserID", "WaylandDisplay"} {
		if got := strings.Count(raw, "${masen."+v+"}"); got != 1 {
			t.Errorf("${masen.%s} appears %d times, want once", v, got)
		}
	}
	if got := strings.Count(raw, "${masen."); got != 3 {
		t.Errorf("found %d ${masen. variables, want 3", got)
	}
	for _, line := range strings.Split(raw, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") && strings.Contains(line, "${masen.") {
			t.Errorf("comment contains a variable: %s", line)
		}
	}
	for _, key := range []string{"profiles:", "entrypoints:"} {
		if n := strings.Count(raw, "\n"+key+"\n"); n != 1 {
			t.Errorf("%s appears %d times, want once", key, n)
		}
	}

	p := parseChecked(t, importStarter(t, starterDirs[0]), starterDirs[0])
	if len(p.Mounts)+len(p.Allow)+len(p.Env)+len(p.Ports) != 0 {
		t.Errorf("the top level grants something: %+v", p.Grants)
	}
	var mounts project.Mounts
	for _, profile := range p.Profiles {
		mounts = append(mounts, profile.Mounts...)
	}
	for _, m := range mounts {
		if !strings.HasPrefix(m.Path, "~/") && m.Path != "/run/user/1000/wayland-0" && m.Path != "/usr/bin/xdg-open" {
			t.Errorf("mount %s does not start with ~/", m.Path)
		}
		if m.Path == "/usr/bin/xdg-open" && m.Mode != "hide" {
			t.Errorf("mount %s has mode %s, want hide", m.Path, m.Mode)
		}
		if m.Mode == "dev" {
			t.Errorf("mount %s has mode dev", m.Path)
		}
	}

	var names []string
	for _, e := range p.Entrypoints {
		names = append(names, e.Name)
	}
	if want := []string{"claude", "vscode"}; !slices.Equal(names, want) {
		t.Errorf("entrypoints = %v, want %v", names, want)
	}
}

// Each entrypoint gets only its own credentials.
func TestStarterTemplateSeparatesCredentials(t *testing.T) {
	p := parseChecked(t, importStarter(t, starterDirs[0]), starterDirs[0])
	const (
		claudeLogin = testHome + "/.claude/.credentials.json"
		wayland     = "/run/user/1000/wayland-0"
	)
	cases := []struct {
		entrypoint string
		has, lacks []string
	}{
		{"claude", []string{claudeLogin, testHome + "/.gitconfig"}, []string{wayland}},
		{"vscode", []string{wayland, testHome + "/.gitconfig"}, []string{claudeLogin}},
	}
	for _, c := range cases {
		paths := grantedPaths(t, p, starterDirs[0], c.entrypoint)
		for _, want := range c.has {
			if !slices.Contains(paths, want) {
				t.Errorf("%s lacks %s", c.entrypoint, want)
			}
		}
		for _, bad := range c.lacks {
			if slices.Contains(paths, bad) {
				t.Errorf("%s gets %s", c.entrypoint, bad)
			}
		}
	}
}

func TestStarterTemplatePorts(t *testing.T) {
	raw := string(readStarter(t))
	if strings.Contains(raw, "\nports:") {
		t.Error("template has an active ports key")
	}
	lines := strings.Split(raw, "\n")
	start := slices.Index(lines, "# ports:")
	if start < 0 || start < slices.Index(lines, "entrypoints:") {
		t.Fatal("commented-out ports block missing after entrypoints:")
	}
	var block []string
	for _, l := range lines[start:] {
		if !strings.HasPrefix(l, "# ") && l != "#" {
			break
		}
		block = append(block, strings.TrimPrefix(l, "# "))
	}
	p := parseChecked(t, strings.Join(block, "\n"), starterDirs[0])
	if len(p.Ports) == 0 {
		t.Error("uncommented block has no ports")
	}
	if got := parseChecked(t, importStarter(t, starterDirs[0]), starterDirs[0]); len(got.Ports) != 0 {
		t.Errorf("imported template has ports %v", got.Ports)
	}
}

// The shared check also covers a profile that no entrypoint uses.
func TestParseCheckedChecksUnusedProfiles(t *testing.T) {
	const directory = "/home/you/src/myproject"
	p, err := project.Parse([]byte("profiles: [{name: spare, env: [HOME]}]\n"), project.Variables{WorkingDir: directory})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := prepareProject(p, testHome, directory); err == nil || !strings.Contains(err.Error(), "profile spare") {
		t.Errorf("an unused profile with env HOME: error = %v", err)
	}
	parseChecked(t, "profiles: [{name: spare, mounts: {~/missing: ro}}]\n", directory)
}
