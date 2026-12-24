package hostrun

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/r4d01/masen/internal/project"
	"github.com/r4d01/masen/internal/spec"
)

const (
	manualGlob = "../../manual/*.md"
	readmeFile = "../../README.md"
)

// yamlExamples returns the bodies of the ```yaml fenced blocks of text.
func yamlExamples(text string) []string {
	const open, shut = "```yaml\n", "\n```"
	var out []string
	for {
		start := strings.Index(text, open)
		if start < 0 {
			return out
		}
		text = text[start+len(open):]
		end := strings.Index(text, shut)
		if end < 0 {
			out = append(out, text)
			return out
		}
		out = append(out, text[:end+1])
		text = text[end+len(shut):]
	}
}

// Each ```yaml block in the manual is a project file or a template. Text that must
// not parse uses another fence language.
func TestManualYAMLExamplesParse(t *testing.T) {
	pages, err := filepath.Glob(filepath.FromSlash(manualGlob))
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) == 0 {
		t.Fatal("no manual pages found")
	}
	pages = append(pages, filepath.FromSlash(readmeFile))
	for _, page := range pages {
		data, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		for i, example := range yamlExamples(string(data)) {
			t.Run(filepath.Base(page)+"/"+strconv.Itoa(i+1), func(t *testing.T) {
				text, err := project.ImportText([]byte(example), "/home/you/src/myproject")
				if err != nil {
					t.Fatalf("import: %v\n%s", err, example)
				}
				parseChecked(t, string(text), "/home/you/src/myproject")
			})
		}
	}
}

func TestYAMLExamplesFinder(t *testing.T) {
	text := "a\n```yaml\nx: 1\n```\ntext\n```sh\nls\n```\n```yaml\ny: 2\n```\n"
	got := yamlExamples(text)
	if len(got) != 2 || got[0] != "x: 1\n" || got[1] != "y: 2\n" {
		t.Errorf("yamlExamples = %q", got)
	}
}

// manualPage returns the text of a manual page.
func manualPage(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "manual", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// The project file of the ports page and its --port command use different host ports.
func TestManualPortsExampleWithPortFlag(t *testing.T) {
	examples := yamlExamples(manualPage(t, "ports.md"))
	if len(examples) == 0 {
		t.Fatal("no yaml example in ports.md")
	}
	p, err := project.Parse([]byte(examples[0]), project.Variables{})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[uint16]bool{}
	for _, entry := range append(p.Ports, "3000") {
		port, err := spec.ParsePort(entry)
		if err != nil {
			t.Fatal(err)
		}
		if seen[port.HostPort] {
			t.Errorf("host port %d is used twice", port.HostPort)
		}
		seen[port.HostPort] = true
	}
	if len(seen) != 2 {
		t.Errorf("host ports = %v, want 2", seen)
	}
}

// The recipe lines use variables, and they expand for another user and project.
func TestManualRecipeVariables(t *testing.T) {
	text := manualPage(t, "recipes.md")
	for _, hard := range []string{"-home-you-src-myproject", "/run/user/1000/wayland-0"} {
		if strings.Contains(text, hard) {
			t.Errorf("recipes.md has the fixed text %q", hard)
		}
	}
	var joined string
	for _, example := range yamlExamples(text) {
		joined += example
	}
	if !strings.Contains(joined, "${masen.UserID}") || !strings.Contains(joined, "${masen.ClaudeCodeEscapedWorkingDirectoryPath}") {
		t.Fatal("the recipes do not use the variables")
	}
	vars := project.Variables{WorkingDir: "/home/me/work/app", UserID: 1234, WaylandDisplay: "wayland-1"}
	for _, example := range yamlExamples(text) {
		if !strings.Contains(example, "${masen.WaylandDisplay}") {
			continue
		}
		p, err := project.Parse([]byte(example), vars)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, m := range p.Mounts {
			found = found || m.Path == "/run/user/1234/wayland-1"
		}
		if !found {
			t.Errorf("no /run/user/1234/wayland-1 in %v", p.Mounts)
		}
	}
}

// A command block with several import sources runs one import: the other
// sources are comments.
func TestManualImportBlocksRunOneImport(t *testing.T) {
	for _, name := range []string{"import-edit.md", "recipes.md", "profiles.md", "usage.md"} {
		for _, block := range shBlocks(manualPage(t, name)) {
			n := 0
			for _, line := range strings.Split(block, "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "masen --import ") || (strings.HasPrefix(line, "masen --workdir ") && strings.Contains(line, " --import ")) {
					n++
				}
			}
			if n > 1 {
				t.Errorf("%s: a block runs %d imports:\n%s", name, n, block)
			}
		}
	}
}

// shBlocks returns the bodies of the ```sh fenced blocks of text.
func shBlocks(text string) []string {
	var out []string
	parts := strings.Split(text, "```sh\n")
	for _, part := range parts[1:] {
		if end := strings.Index(part, "```"); end >= 0 {
			out = append(out, part[:end])
		}
	}
	return out
}
