package project

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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
	text, err := ImportText(readStarter(t), directory)
	if err != nil {
		t.Fatalf("import for %s: %v", directory, err)
	}
	return string(text)
}

// prepareEntrypoint prepares the top level and the profiles of one entrypoint, as a run does.
func prepareEntrypoint(f File, e Entrypoint, directory string) (spec.Prepared, error) {
	sources := []spec.Source{{Origin: spec.OriginProject, Mounts: f.Mounts, Ports: f.Ports, Allow: f.Allow, Env: f.Env}}
	for _, name := range e.Use {
		i := slices.IndexFunc(f.Profiles, func(p Profile) bool { return p.Name == name })
		if i < 0 {
			return spec.Prepared{}, fmt.Errorf("no profile %q", name)
		}
		g := f.Profiles[i].Grants
		sources = append(sources, spec.Source{Origin: spec.ProfileOrigin(name), Mounts: g.Mounts, Ports: g.Ports, Allow: g.Allow, Env: g.Env})
	}
	return spec.PrepareSources(sources, testHome, directory)
}

// parseAndCheck decodes text with Parse. It prepares the top level and every entrypoint
// for the working directory.
func parseAndCheck(t *testing.T, text, directory string) File {
	t.Helper()
	p, err := Parse([]byte(text), Variables{WorkingDir: directory, UserID: 1000})
	if err != nil {
		t.Fatalf("Parse: %v\n%s", err, text)
	}
	if _, err := prepareTop(p.Grants, testHome, directory); err != nil {
		t.Fatalf("spec.PrepareSources: %v", err)
	}
	for _, e := range p.Entrypoints {
		if _, err := prepareEntrypoint(p, e, directory); err != nil {
			t.Fatalf("entrypoint %s: %v", e.Name, err)
		}
	}
	return p
}

// grantedPaths returns the mount paths that the entrypoint gets.
func grantedPaths(t *testing.T, f File, name string) []string {
	t.Helper()
	i := slices.IndexFunc(f.Entrypoints, func(e Entrypoint) bool { return e.Name == name })
	if i < 0 {
		t.Fatalf("no entrypoint %s", name)
	}
	var paths []string
	for _, m := range f.Mounts {
		paths = append(paths, m.Path)
	}
	for _, u := range f.Entrypoints[i].Use {
		for _, p := range f.Profiles {
			if p.Name == u {
				for _, m := range p.Mounts {
					paths = append(paths, m.Path)
				}
			}
		}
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
			p := parseAndCheck(t, text, directory)
			want := "~/.claude/projects/" + claudeName(directory)
			claude := p.Profiles[slices.IndexFunc(p.Profiles, func(q Profile) bool { return q.Name == "claude" })]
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

	p := parseAndCheck(t, importStarter(t, starterDirs[0]), starterDirs[0])
	if len(p.Mounts)+len(p.Allow)+len(p.Env)+len(p.Ports) != 0 {
		t.Errorf("the top level grants something: %+v", p.Grants)
	}
	var mounts Mounts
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
	if want := []string{"claude", "vscode", "gh-status"}; !slices.Equal(names, want) {
		t.Errorf("entrypoints = %v, want %v", names, want)
	}
}

// Each entrypoint gets only its own credentials.
func TestStarterTemplateSeparatesCredentials(t *testing.T) {
	p := parseAndCheck(t, importStarter(t, starterDirs[0]), starterDirs[0])
	const (
		claudeLogin = "~/.claude/.credentials.json"
		ghLogin     = "~/.config/gh/"
		wayland     = "/run/user/1000/wayland-0"
	)
	cases := []struct {
		entrypoint string
		has, lacks []string
	}{
		{"claude", []string{claudeLogin, "~/.gitconfig"}, []string{ghLogin, wayland}},
		{"vscode", []string{wayland, "~/.gitconfig"}, []string{claudeLogin, ghLogin}},
		{"gh-status", []string{ghLogin, "~/.gitconfig"}, []string{claudeLogin, wayland}},
	}
	for _, c := range cases {
		paths := grantedPaths(t, p, c.entrypoint)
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

func TestWorkingDirectoryExpandsInMountPaths(t *testing.T) {
	const tmpl = "mounts:\n" +
		"  ${masen.WorkingDirectory}: rw   # ${masen.WorkingDirectory}\n" +
		"  \"${masen.WorkingDirectory}/d\": ro\n" +
		"  '${masen.WorkingDirectory}/s': ro\n" +
		"# ${masen.WorkingDirectory}\n"
	directories := []string{
		"/home/you/src/myproject", "/home/you/my project", "/home/you/a_b", "/home/you/a.b",
		"/home/you/a-b", "/home/you/a+b", "/home/you/ünï-プロジェクト",
		"/home/you/a#b", "/home/you/a:b", `/home/you/a"b`, "/home/you/a'b", `/home/you/a\b`,
		"/home/you/a,b", "/home/you/[a]{b}",
	}
	for _, directory := range directories {
		t.Run(directory, func(t *testing.T) {
			text, err := ImportText([]byte(tmpl), directory)
			if err != nil {
				t.Fatal(err)
			}
			p, err := Parse(text, Variables{WorkingDir: directory})
			if err != nil {
				t.Fatalf("Parse: %v\n%s", err, text)
			}
			want := Mounts{{Path: directory, Mode: spec.ModeRW}, {Path: directory + "/d", Mode: spec.ModeRO}, {Path: directory + "/s", Mode: spec.ModeRO}}
			if !slices.Equal(p.Mounts, want) {
				t.Errorf("mounts = %v, want %v", p.Mounts, want)
			}
			if !strings.Contains(string(text), "${masen.WorkingDirectory}") {
				t.Errorf("the text lost its variables:\n%s", text)
			}
		})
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
	p := parseAndCheck(t, strings.Join(block, "\n"), starterDirs[0])
	if len(p.Ports) == 0 {
		t.Error("uncommented block has no ports")
	}
	if got := parseAndCheck(t, importStarter(t, starterDirs[0]), starterDirs[0]); len(got.Ports) != 0 {
		t.Errorf("imported template has ports %v", got.Ports)
	}
}

func TestMountsRefusedForWorkDir(t *testing.T) {
	for _, text := range []string{"mounts: {x: ro, ./x: rw}\n", "mounts: {/proc: ro}\n"} {
		p, err := Parse([]byte(text), Variables{})
		if err != nil {
			t.Fatalf("Parse %q: %v", text, err)
		}
		if _, err := prepareTop(Grants{Mounts: p.Mounts}, testHome, "/home/you/src/myproject"); err == nil {
			t.Errorf("%q was accepted", text)
		}
	}
}
