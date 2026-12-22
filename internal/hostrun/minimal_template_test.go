package hostrun

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/r4d01/masen/internal/project"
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
	text, err := project.ImportText(data, "/home/you/src/myproject")
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	p := parseChecked(t, string(text), "/home/you/src/myproject")
	if len(p.Entrypoints) != 1 || p.Entrypoints[0].Name != "hello" {
		t.Errorf("entrypoints = %v, want only hello", p.Entrypoints)
	}
	if len(p.Mounts)+len(p.Allow)+len(p.Env)+len(p.Ports) != 0 {
		t.Errorf("the minimal template grants access: %+v", p)
	}
}

// The README shows the minimal template word for word.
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
