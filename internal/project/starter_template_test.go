package project

import (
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

// parseAndCheck decodes text with Parse and runs spec.Prepare for the working
// directory.
func parseAndCheck(t *testing.T, text, directory string) File {
	t.Helper()
	p, err := Parse([]byte(text), Variables{WorkingDir: directory, UserID: 1000})
	if err != nil {
		t.Fatalf("Parse: %v\n%s", err, text)
	}
	if _, err := spec.Prepare(p.Mounts, p.Ports, p.Allow, p.Env, testHome, directory); err != nil {
		t.Fatalf("spec.Prepare: %v", err)
	}
	return p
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
			if !slices.ContainsFunc(p.Mounts, func(m spec.MountEntry) bool { return m.Path == want && m.Mode == spec.ModeRW }) {
				t.Errorf("no rw mount %s in %v", want, p.Mounts)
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
	for _, key := range []string{"mounts:", "allow:", "env:"} {
		if n := strings.Count(raw, "\n"+key+"\n"); n != 1 {
			t.Errorf("%s appears %d times, want once", key, n)
		}
	}

	p := parseAndCheck(t, importStarter(t, starterDirs[0]), starterDirs[0])
	for _, m := range p.Mounts {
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
	if start < 0 || start < slices.Index(lines, "env:") {
		t.Fatal("commented-out ports block missing after env:")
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
		if _, err := spec.Prepare(p.Mounts, nil, nil, nil, testHome, "/home/you/src/myproject"); err == nil {
			t.Errorf("%q was accepted", text)
		}
	}
}
