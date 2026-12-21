package project

import (
	"reflect"
	"strings"
	"testing"

	"github.com/r4d01/masen/internal/spec"
)

func TestParseProfiles(t *testing.T) {
	p, err := Parse([]byte(`mounts:
  /top: ro
profiles:
  - name: claude
    mounts:
      ${masen.WorkingDirectory}/.claude: rw
      /empty:
    env: [TOKEN]
    allow: [example.com]
    ports: ["3000"]
  - name: bare
`), Variables{WorkingDir: "/w"})
	if err != nil {
		t.Fatal(err)
	}
	want := Profiles{
		{Name: "claude", Grants: Grants{
			Mounts: Mounts{{Path: "/w/.claude", Mode: spec.ModeRW}, {Path: "/empty", Mode: spec.ModeRO}},
			Env:    []string{"TOKEN"},
			Allow:  []string{"example.com"},
			Ports:  []string{"3000"},
		}},
		{Name: "bare"},
	}
	if !reflect.DeepEqual(p.Profiles, want) {
		t.Fatalf("got %+v", p.Profiles)
	}
	if len(p.Mounts) != 1 || p.Mounts[0].Path != "/top" {
		t.Errorf("top level = %+v", p.Mounts)
	}
}

func TestParseProfileErrors(t *testing.T) {
	for _, c := range []struct{ name, yaml, want string }{
		{"not a list", "profiles:\n  a: b\n", "line 2: profiles must be a list"},
		{"not a mapping", "profiles:\n  - git\n", "line 2: a profile must be a mapping"},
		{"no name", "profiles:\n  - env: [A]\n", "line 2: profile needs a name"},
		{"bad name", "profiles:\n  - name: \"a b\"\n", "line 2: profile name must be"},
		{"duplicate", "profiles:\n  - name: a\n  - name: a\n", `line 3: profile name "a" is listed twice`},
		{"duplicate field", "profiles:\n  - name: a\n    name: b\n", `line 3: profile field "name" is given twice`},
		{"use in profile", "profiles:\n  - name: a\n    use: [b]\n", "line 3: a profile cannot have use"},
		{"unknown field", "profiles:\n  - name: a\n    x: 1\n", `line 3: field "x" not allowed in a profile`},
		{"bad mode", "profiles:\n  - name: a\n    mounts:\n      /x: bad\n", `profile a: mounts: "/x": unknown mount mode "bad" (use hide, ro, overlay, rw or dev)`},
		{"bad mounts", "profiles:\n  - name: a\n    mounts: [x]\n", "line 3: mounts must be a mapping"},
		{"bad env", "profiles:\n  - name: a\n    env: x\n", "line 3"},
		{"bad variable", "profiles:\n  - name: a\n    mounts:\n      ${masen.Foo}: ro\n", "line 4: unknown variable"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse([]byte(c.yaml), Variables{})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want %q", err, c.want)
			}
		})
	}
}

func TestParseTopLevelUseIsRefused(t *testing.T) {
	if _, err := Parse([]byte("use: [a]\n"), Variables{}); err == nil {
		t.Fatal("a top level use was accepted")
	}
}
