package profile

import (
	"strings"
	"testing"

	"github.com/r4d01/masen/internal/spec"
)

func TestTemplateHeader(t *testing.T) {
	got := string(Template("/home/you/src/p"))
	want := "# masen profile for /home/you/src/p\n# (the file name is a hash of that folder's path)\n#\n" +
		"# profileId names this profile in the clone list of masen --init. It is a\n" +
		"# free label: masen never compares it with the folder.\n" +
		"profileId: \"/home/you/src/p\"\n#\n# Everything below is commented out, so this profile grants nothing beyond\n"
	if !strings.HasPrefix(got, want) {
		t.Errorf("header:\n%s", got)
	}
}

func TestTemplateControlCharacters(t *testing.T) {
	for _, cwd := range []string{"/a\nmounts: {x: rw}", "/a\x1b[31m", "/a\rb", "/a\x7fb"} {
		got := string(Template(cwd))
		lines := strings.Split(got, "\n")
		if !strings.HasPrefix(lines[0], "# masen profile for ") || !strings.HasPrefix(lines[1], "# (the file name") {
			t.Errorf("%q: header spans lines: %q", cwd, lines[:2])
		}
		ids := 0
		for i, l := range lines {
			if strings.HasPrefix(l, "profileId: ") {
				ids++
			} else if l != "" && !strings.HasPrefix(l, "#") {
				t.Errorf("%q: line %d is not a comment: %q", cwd, i, l)
			}
		}
		p, err := Parse([]byte(got))
		if err != nil || ids != 1 || p.ID != cwd || len(p.Mounts)+len(p.Allow)+len(p.Env) != 0 {
			t.Errorf("%q: %+v, %v", cwd, p, err)
		}
	}
}

func TestProfileIDLineRoundTrip(t *testing.T) {
	for _, cwd := range []string{"/a: b", "/a #b", `/a"b'c`, `/a\b`, "/a\nb", "/é/日本", "/a\x00b", "/a\tb", "/a\u2028b"} {
		for name, text := range map[string][]byte{"template": Template(cwd), "starter": StarterText(cwd, []string{"Codex"})} {
			p, err := Parse(text)
			if err != nil || p.ID != cwd || p.IDLine == 0 {
				t.Errorf("%s %q: %+v, %v", name, cwd, p, err)
			}
		}
	}
}

func TestTemplateIsEmptyProfile(t *testing.T) {
	p, err := Parse(Template("/home/you/p"))
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != "/home/you/p" || len(p.Mounts) != 0 || len(p.Allow) != 0 || len(p.Env) != 0 {
		t.Errorf("not empty: %+v", p)
	}
	if err := specCheck(p); err != nil {
		t.Errorf("spec.Check: %v", err)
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
	got := string(Template(""))
	for _, w := range []string{"mounts", "allow", "env", "hide", "ro", "overlay", "rw", "#  - GOFLAGS"} {
		if !strings.Contains(got, w) {
			t.Errorf("template lacks %q", w)
		}
	}
}

func TestTemplateFiveModes(t *testing.T) {
	got := string(Template(""))
	for _, w := range []string{"hide (", "ro (", "overlay (", "rw (", "dev (device nodes only, e.g. /dev/ttyACM0", "#  /dev/ttyACM0: dev"} {
		if !strings.Contains(got, w) {
			t.Errorf("template lacks %q", w)
		}
	}
}
