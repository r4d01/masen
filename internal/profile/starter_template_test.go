package profile

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/r4d01/masen/internal/spec"
)

const (
	starterPath = "../../templates/starter.yaml.tmpl"
	readmePath  = "../../README.md"
	testHome    = "/home/you"
)

var starterFolders = []string{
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

// importStarter imports the starter template for folder and returns the text.
func importStarter(t *testing.T, folder string) string {
	t.Helper()
	text, err := ImportText(readStarter(t), folder, ImportHost{UserID: 1000})
	if err != nil {
		t.Fatalf("import for %s: %v", folder, err)
	}
	return string(text)
}

// parseAndCheck decodes text with Parse and runs spec.Check on the result.
func parseAndCheck(t *testing.T, text string) Profile {
	t.Helper()
	p, err := Parse([]byte(text))
	if err != nil {
		t.Fatalf("Parse: %v\n%s", err, text)
	}
	var mounts []spec.MountEntry
	for _, m := range p.Mounts {
		mounts = append(mounts, spec.MountEntry{Path: m.Path, Mode: spec.Mode(m.Mode)})
	}
	if err := spec.Check(mounts, p.Ports, p.Allow, p.Env, testHome); err != nil {
		t.Fatalf("spec.Check: %v", err)
	}
	return p
}

// readmeBlock returns the first yaml block after marker in the README.
func readmeBlock(t *testing.T, marker string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.FromSlash(readmePath))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	i := strings.Index(text, marker)
	if i < 0 {
		t.Fatalf("README section %q not found", marker)
	}
	text = text[i+len(marker):]
	const open = "```yaml\n"
	start := strings.Index(text, open)
	if start < 0 {
		t.Fatalf("README section %q has no yaml block", marker)
	}
	text = text[start+len(open):]
	end := strings.Index(text, "```")
	if end < 0 {
		t.Fatalf("README section %q: yaml block is not closed", marker)
	}
	return text[:end]
}

func TestStarterTemplateImports(t *testing.T) {
	for _, folder := range starterFolders {
		t.Run(folder, func(t *testing.T) {
			text := importStarter(t, folder)
			if !strings.HasPrefix(text, "# masen profile for "+folder+"\n") {
				t.Errorf("first line is not the folder line:\n%s", text)
			}
			p := parseAndCheck(t, text)
			want := "~/.claude/projects/" + claudeName(folder)
			if !slices.ContainsFunc(p.Mounts, func(m Mount) bool { return m.Path == want && m.Mode == "rw" }) {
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
	for _, word := range []string{"adapt"} {
		if !strings.Contains(raw, word) {
			t.Errorf("template does not contain %q", word)
		}
	}
	for _, key := range []string{"mounts:", "allow:", "env:"} {
		if n := strings.Count(raw, "\n"+key+"\n"); n != 1 {
			t.Errorf("%s appears %d times, want once", key, n)
		}
	}

	p := parseAndCheck(t, importStarter(t, starterFolders[0]))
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

	// Every active entry line has a trailing comment; the parts come in order.
	section := ""
	var parts []string
	for _, line := range strings.Split(raw, "\n") {
		if m := regexp.MustCompile(`^(\w+):$`).FindStringSubmatch(line); m != nil {
			section = m[1]
			continue
		}
		trimmed := strings.TrimSpace(line)
		if section == "" || trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			if section == "mounts" {
				for _, name := range []string{"Claude (", "VS Code (", "Git (", "GitHub CLI ("} {
					if strings.HasPrefix(trimmed, "# "+name) {
						parts = append(parts, strings.TrimSuffix(name, " ("))
					}
				}
			}
			continue
		}
		if !strings.Contains(line, " # ") {
			t.Errorf("%s: active line without a trailing comment: %q", section, line)
		}
	}
	if want := []string{"Claude", "VS Code", "Git", "GitHub CLI"}; !slices.Equal(parts, want) {
		t.Errorf("part comments in mounts = %v, want %v", parts, want)
	}
}

// entries lists the entry lines of a YAML text per top-level key, in order and
// without repeats: active entries as written and commented alternatives as
// "# - X". Comment-only lines and "(listed under ...)" copies are skipped.
func entries(text string) map[string][]string {
	out := map[string][]string{}
	key := ""
	key2 := regexp.MustCompile(`^(\w+):$`)
	for _, line := range strings.Split(text, "\n") {
		if m := key2.FindStringSubmatch(line); m != nil {
			key = m[1]
			continue
		}
		t := strings.TrimSpace(line)
		if key == "" || t == "" {
			continue
		}
		if strings.HasPrefix(t, "#") && !strings.HasPrefix(t, "# - ") {
			continue
		}
		if strings.Contains(t, "(listed under") {
			continue
		}
		if i := strings.Index(t[1:], " #"); i >= 0 {
			t = t[:i+1]
		}
		t = strings.TrimSpace(t)
		if !slices.Contains(out[key], t) {
			out[key] = append(out[key], t)
		}
	}
	return out
}

func TestStarterTemplateMatchesReadme(t *testing.T) {
	var union string
	for _, marker := range []string{"**Claude Code.**", "**VS Code.**", "**Git.**", "**GitHub CLI.**"} {
		union += readmeBlock(t, marker)
	}
	want := entries(union)
	got := entries(importStarter(t, "/home/you/src/myproject"))
	for _, key := range []string{"mounts", "allow", "env"} {
		if len(want[key]) == 0 {
			t.Errorf("README blocks have no %s entries", key)
		}
		if !slices.Equal(got[key], want[key]) {
			t.Errorf("%s differ:\n template: %q\n README:   %q", key, got[key], want[key])
		}
	}
}

func TestReadmeBlockNamesSection(t *testing.T) {
	// The helper's failure message names the section; check the lookup itself.
	if !strings.Contains(readmeBlock(t, "**Git.**"), "~/.gitconfig") {
		t.Error("Git block does not hold ~/.gitconfig")
	}
}

func TestImportTextWorkingDirectoryDecodes(t *testing.T) {
	const tmpl = "mounts:\n" +
		"  ${masen.WorkingDirectory}: rw   # ${masen.WorkingDirectory}\n" +
		"  \"${masen.WorkingDirectory}/d\": ro\n" +
		"  '${masen.WorkingDirectory}/s': ro\n" +
		"# ${masen.WorkingDirectory}\n"
	folders := []string{
		"/home/you/src/myproject", "/home/you/my project", "/home/you/a_b", "/home/you/a.b",
		"/home/you/a-b", "/home/you/a+b", "/home/you/a@b", "/home/you/ünï-プロジェクト",
	}
	for _, folder := range folders {
		t.Run(folder, func(t *testing.T) {
			text, err := ImportText([]byte(tmpl), folder, ImportHost{})
			if err != nil {
				t.Fatal(err)
			}
			p, err := Parse(text)
			if err != nil {
				t.Fatalf("Parse: %v\n%s", err, text)
			}
			want := []Mount{{Path: folder, Mode: "rw"}, {Path: folder + "/d", Mode: "ro"}, {Path: folder + "/s", Mode: "ro"}}
			if !slices.Equal(p.Mounts, want) {
				t.Errorf("mounts = %v, want %v", p.Mounts, want)
			}
			if !strings.Contains(string(text), "\n# "+folder+"\n") || !strings.Contains(string(text), "# "+folder+"\n  \"") {
				t.Errorf("comments do not hold the folder:\n%s", text)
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
	p := parseAndCheck(t, strings.Join(block, "\n"))
	if len(p.Ports) == 0 {
		t.Error("uncommented block has no ports")
	}
	if got := parseAndCheck(t, importStarter(t, starterFolders[0])); len(got.Ports) != 0 {
		t.Errorf("imported template has ports %v", got.Ports)
	}
}

func TestStarterTemplateClaudeIDE(t *testing.T) {
	raw := string(readStarter(t))
	if strings.Contains(raw, "\nclaude:") {
		t.Error("template has an active claude key")
	}
	lines := strings.Split(raw, "\n")
	header := slices.Index(lines, "# Claude (Claude Code): link to the VS Code window of this folder")
	start := slices.Index(lines, "# claude:")
	ports := slices.Index(lines, "# ports:")
	if header < 0 || start < header || header < slices.Index(lines, "env:") || start > ports {
		t.Fatalf("commented-out claude block misplaced: header %d, claude %d, ports %d", header, start, ports)
	}
	comment := strings.Join(lines[header:start], "\n")
	for _, want := range []string{"diffs", "every VS Code window's token", "~/.claude/ide", "editor channel", "VS Code restarts"} {
		if !strings.Contains(strings.ReplaceAll(comment, "\n# ", " "), want) {
			t.Errorf("claude comment lacks %q", want)
		}
	}
	var block []string
	for _, l := range lines[start:] {
		if !strings.HasPrefix(l, "# claude:") && !strings.HasPrefix(l, "#   ") {
			break
		}
		block = append(block, strings.TrimPrefix(l, "# "))
	}
	if p := parseAndCheck(t, strings.Join(block, "\n")); !p.Claude.IDE {
		t.Error("uncommented block does not turn ide on")
	}
	if got := parseAndCheck(t, importStarter(t, starterFolders[0])); got.Claude.IDE {
		t.Error("imported template turns ide on")
	}
}
