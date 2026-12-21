package profile

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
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

// Every ```yaml block in the manual is a profile or a template. Text that is
// not meant to parse must use another fence language.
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
				text, err := ImportText([]byte(example), "/home/you/src/myproject", ImportHost{UserID: 1000})
				if err != nil {
					t.Fatalf("import: %v\n%s", err, example)
				}
				parseAndCheck(t, string(text), "/home/you/src/myproject")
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
