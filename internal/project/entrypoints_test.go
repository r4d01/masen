package project

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseEntrypoints(t *testing.T) {
	p, err := Parse([]byte(`entrypoints:
  - name: claude
    command: [env, DISABLE_AUTOUPDATER=1, claude]
    description: "Claude Code"
  - name: a.b_c-1
    command: [bash]
`), Variables{})
	if err != nil {
		t.Fatal(err)
	}
	want := Entrypoints{
		{Name: "claude", Command: []string{"env", "DISABLE_AUTOUPDATER=1", "claude"}, Description: "Claude Code"},
		{Name: "a.b_c-1", Command: []string{"bash"}},
	}
	if !reflect.DeepEqual(p.Entrypoints, want) {
		t.Fatalf("got %+v", p.Entrypoints)
	}
	if p, err = Parse([]byte("entrypoints:\n"), Variables{}); err != nil || len(p.Entrypoints) != 0 {
		t.Fatalf("empty: %v %v", p.Entrypoints, err)
	}
}

func TestParseEntrypointEmptyLaterArgument(t *testing.T) {
	p, err := Parse([]byte("entrypoints:\n  - name: a\n    command: [echo, \"\"]\n"), Variables{})
	if err != nil || len(p.Entrypoints) != 1 || len(p.Entrypoints[0].Command) != 2 {
		t.Fatalf("got %+v, %v", p.Entrypoints, err)
	}
}

func TestParseEntrypointErrors(t *testing.T) {
	for _, c := range []struct{ name, yaml, want string }{
		{"not a list", "entrypoints:\n  a: b\n", "line 2: entrypoints must be a list"},
		{"not a mapping", "entrypoints:\n  - bash\n", "line 2: an entrypoint must be a mapping"},
		{"no name", "entrypoints:\n  - command: [a]\n", "line 2: entrypoint needs a name"},
		{"no command", "entrypoints:\n  - name: a\n", `line 2: entrypoint "a" needs a command`},
		{"bad name", "entrypoints:\n  - name: \"a b\"\n    command: [a]\n", "line 2: entrypoint name must be"},
		{"empty name", "entrypoints:\n  - name: \"\"\n    command: [a]\n", "line 2: entrypoint name must be"},
		{"number name", "entrypoints:\n  - name: 12\n    command: [a]\n", "line 2: entrypoint name must be"},
		{"duplicate", "entrypoints:\n  - name: a\n    command: [a]\n  - name: a\n    command: [b]\n", `line 4: entrypoint name "a" is listed twice`},
		{"empty command", "entrypoints:\n  - name: a\n    command: []\n", "line 3: entrypoint command must be a non-empty list"},
		{"string command", "entrypoints:\n  - name: a\n    command: bash -l\n", "line 3: entrypoint command must be a non-empty list"},
		{"non-string word", "entrypoints:\n  - name: a\n    command: [a, 1]\n", "line 3: entrypoint command must be a non-empty list"},
		{"empty program", "entrypoints:\n  - name: a\n    command: [\"\"]\n", "line 3: entrypoint command needs a program name"},
		{"empty program with args", "entrypoints:\n  - name: a\n    command: [\"\", x]\n", "line 3: entrypoint command needs a program name"},
		{"NUL argument", "entrypoints:\n  - name: a\n    command:\n      - echo\n      - \"\\0\"\n", "line 5: entrypoint command must not contain a NUL"},
		{"NUL program", "entrypoints:\n  - name: a\n    command: [\"a\\0b\"]\n", "line 3: entrypoint command must not contain a NUL"},
		{"unknown field", "entrypoints:\n  - name: a\n    command: [a]\n    env: {A: b}\n", `line 4: field "env" not allowed`},
		{"duplicate field", "entrypoints:\n  - name: a\n    name: b\n    command: [a]\n", `line 3: entrypoint field "name" is given twice`},
		{"bad description", "entrypoints:\n  - name: a\n    command: [a]\n    description: [x]\n", "line 4: entrypoint description must be a string"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse([]byte(c.yaml), Variables{})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want %q", err, c.want)
			}
		})
	}
}

func TestParseEntrypointUse(t *testing.T) {
	p, err := Parse([]byte(`profiles:
  - name: git
  - name: gh
entrypoints:
  - name: a
    command: [a]
    use: [git, gh]
  - name: b
    command: [b]
`), Variables{})
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Entrypoints[0].Use; !reflect.DeepEqual(got, []string{"git", "gh"}) {
		t.Errorf("use = %v", got)
	}
	if p.Entrypoints[1].Use != nil {
		t.Errorf("use = %v, want none", p.Entrypoints[1].Use)
	}
}

func TestParseEntrypointUseErrors(t *testing.T) {
	const pre = "profiles:\n  - name: git\nentrypoints:\n  - name: a\n    command: [a]\n"
	for _, c := range []struct{ name, yaml, want string }{
		{"unknown name", pre + "    use: [git, nope]\n", `line 6: entrypoint "a" uses profile "nope", which is not in profiles`},
		{"no profiles", "entrypoints:\n  - name: a\n    command: [a]\n    use:\n      - git\n", `line 5: entrypoint "a" uses profile "git"`},
		{"not a list", pre + "    use: git\n", "line 6: entrypoint use must be a list of profile names"},
		{"not a string", pre + "    use: [1]\n", "line 6: entrypoint use must be a list of profile names"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse([]byte(c.yaml), Variables{})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want %q", err, c.want)
			}
		})
	}
}
