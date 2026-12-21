package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	minimalPath = "../../templates/minimal.yaml.tmpl"
	readmePath  = "../../README.md"
)

func TestMinimalTemplateImports(t *testing.T) {
	data, err := os.ReadFile(filepath.FromSlash(minimalPath))
	if err != nil {
		t.Fatal(err)
	}
	text, err := ImportText(data, "/home/you/src/myproject", ImportHost{UserID: 1000})
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	p := parseAndCheck(t, string(text))
	if len(p.Entrypoints) != 1 || p.Entrypoints[0].Name != "hello" {
		t.Errorf("entrypoints = %v, want only hello", p.Entrypoints)
	}
	if len(p.Mounts)+len(p.Allow)+len(p.Env)+len(p.Ports) != 0 {
		t.Errorf("the minimal template grants access: %+v", p)
	}
}

// The README shows the minimal template verbatim.
func TestReadmeShowsMinimalTemplate(t *testing.T) {
	tmpl, err := os.ReadFile(filepath.FromSlash(minimalPath))
	if err != nil {
		t.Fatal(err)
	}
	readme, err := os.ReadFile(filepath.FromSlash(readmePath))
	if err != nil {
		t.Fatal(err)
	}
	for _, block := range yamlExamples(string(readme)) {
		if block == string(tmpl) {
			return
		}
	}
	t.Errorf("no yaml block of the README equals %s", minimalPath)
}

func TestReadmeLength(t *testing.T) {
	readme, err := os.ReadFile(filepath.FromSlash(readmePath))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(readme), "\n"); n < 100 || n > 150 {
		t.Errorf("README has %d lines, want 100 to 150", n)
	}
}
