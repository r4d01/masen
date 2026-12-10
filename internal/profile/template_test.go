package profile

import (
	"strings"
	"testing"

	"github.com/r4d01/masen/internal/spec"
)

func TestTemplateHeaders(t *testing.T) {
	got := string(Template("", "/home/you/src/p"))
	if !strings.HasPrefix(got, "# masen profile for /home/you/src/p\n# (the file name is a hash of that folder's path)\n#\n") {
		t.Errorf("default header:\n%s", got)
	}
	got = string(Template("work", "/ignored"))
	if !strings.HasPrefix(got, "# masen profile work\n#\n") || strings.Contains(got, "hash of that folder") || strings.Contains(got, "/ignored") {
		t.Errorf("named header:\n%s", got)
	}
}

func TestTemplateControlCharacters(t *testing.T) {
	for _, cwd := range []string{"/a\nmounts: {x: rw}", "/a\x1b[31m", "/a\rb", "/a\x7fb"} {
		got := string(Template("", cwd))
		lines := strings.Split(got, "\n")
		if !strings.HasPrefix(lines[0], "# masen profile for ") || !strings.HasPrefix(lines[1], "# (the file name") {
			t.Errorf("%q: header spans lines: %q", cwd, lines[:2])
		}
		for i, l := range lines {
			if l != "" && !strings.HasPrefix(l, "#") {
				t.Errorf("%q: line %d is not a comment: %q", cwd, i, l)
			}
		}
		p, err := Parse([]byte(got))
		if err != nil || len(p.Mounts)+len(p.Allow)+len(p.Env) != 0 {
			t.Errorf("%q: %+v, %v", cwd, p, err)
		}
	}
}

func TestTemplateIsEmptyProfile(t *testing.T) {
	for _, name := range []string{"", "work"} {
		p, err := Parse(Template(name, "/home/you/p"))
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Mounts) != 0 || len(p.Allow) != 0 || len(p.Env) != 0 {
			t.Errorf("not empty: %+v", p)
		}
		if err := specCheck(p); err != nil {
			t.Errorf("spec.Check: %v", err)
		}
	}
}

// specCheck runs spec.Check on a decoded profile, with /home/you as the home
// folder.
func specCheck(p Profile) error {
	var mounts []spec.MountEntry
	for _, m := range p.Mounts {
		mounts = append(mounts, spec.MountEntry{Path: m.Path, Mode: spec.Mode(m.Mode)})
	}
	return spec.Check(mounts, p.Allow, p.Env, "/home/you")
}

func TestTemplateBody(t *testing.T) {
	got := string(Template("x", ""))
	for _, w := range []string{"mounts", "allow", "env", "hide", "ro", "overlay", "rw", "#  - GOFLAGS"} {
		if !strings.Contains(got, w) {
			t.Errorf("template lacks %q", w)
		}
	}
}

func TestTemplateFiveModes(t *testing.T) {
	got := string(Template("x", ""))
	for _, w := range []string{"hide (", "ro (", "overlay (", "rw (", "dev (device nodes only, e.g. /dev/ttyACM0", "#  /dev/ttyACM0: dev"} {
		if !strings.Contains(got, w) {
			t.Errorf("template lacks %q", w)
		}
	}
}
