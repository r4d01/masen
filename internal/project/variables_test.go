package project

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestExpandVariables(t *testing.T) {
	v := Variables{WorkingDir: "/home/you/a:b#c", UserID: 1234, WaylandDisplay: "wayland-1"}
	tests := []struct{ in, want string }{
		{"plain", "plain"},
		{"${masen.WorkingDirectory}/x", "/home/you/a:b#c/x"},
		{"${masen.ClaudeCodeEscapedWorkingDirectoryPath}${masen.UserID}", "-home-you-a-b-c1234"},
		{"/run/user/${masen.UserID}/${masen.WaylandDisplay}", "/run/user/1234/wayland-1"},
		{"${HOME} $masen.X ${ masen.X} ${MASEN.X} ${masen", "${HOME} $masen.X ${ masen.X} ${MASEN.X} ${masen"},
	}
	for _, tt := range tests {
		got, err := v.expand(tt.in)
		if err != nil || got != tt.want {
			t.Errorf("%q: got %q, %v; want %q", tt.in, got, err, tt.want)
		}
	}
}

func TestExpandDoesNotRescan(t *testing.T) {
	got, err := Variables{WorkingDir: "${masen.UserID}"}.expand("${masen.WorkingDirectory}|${masen.WorkingDirectory}")
	if err != nil || got != "${masen.UserID}|${masen.UserID}" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestWaylandDisplayDefault(t *testing.T) {
	got, err := Variables{}.expand("${masen.WaylandDisplay}")
	if err != nil || got != "wayland-0" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestVariableErrors(t *testing.T) {
	const known = "Use one of: ${masen.WorkingDirectory}, ${masen.ClaudeCodeEscapedWorkingDirectoryPath}, ${masen.UserID}, ${masen.WaylandDisplay}"
	tests := []struct{ name, in, want string }{
		{"unknown mount", "mounts:\n  ${masen.Foo}: ro\n", "line 2: unknown variable ${masen.Foo}. " + known},
		{"wrong case", "mounts:\n  a: ro\n  ${masen.workingDirectory}: ro\n", "line 3: unknown variable ${masen.workingDirectory}. " + known},
		{"nested", "mounts:\n  ${masen.${masen.WorkingDirectory}}: ro\n", "line 2: unknown variable ${masen.${masen.WorkingDirectory}. " + known},
		{"unclosed", "mounts:\n  ${masen.WorkingDirectory: ro\n", "line 2: ${masen. has no closing }"},
		{"unknown command", "entrypoints:\n  - name: a\n    command:\n      - echo\n      - ${masen.Foo}\n", "line 5: unknown variable ${masen.Foo}. " + known},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.in), Variables{WorkingDir: "/a"})
			if err == nil || err.Error() != tt.want {
				t.Errorf("got %v, want %q", err, tt.want)
			}
		})
	}
}

func TestWaylandDisplayErrors(t *testing.T) {
	const pre = "line 2: cannot expand ${masen.WaylandDisplay}: WAYLAND_DISPLAY is "
	const notName = ", not a socket name. Write the socket path in the project file instead"
	const control = ", which has a control character. Write the socket path in the project file instead"
	tests := []struct{ name, display, want string }{
		{"absolute path", "/x/y", pre + `"/x/y"` + notName},
		{"relative path", "a/b", pre + `"a/b"` + notName},
		{"dot", ".", pre + `"."` + notName},
		{"dot dot", "..", pre + `".."` + notName},
		{"control character", "a\nb", pre + `"a\nb"` + control},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte("mounts:\n  /run/${masen.WaylandDisplay}: ro\n"), Variables{WaylandDisplay: tt.display})
			if err == nil || err.Error() != tt.want {
				t.Errorf("got %v, want %q", err, tt.want)
			}
		})
	}
	// The value is not YAML, so characters that YAML reads in another way are
	// accepted.
	p, err := Parse([]byte("mounts:\n  /run/${masen.WaylandDisplay}: ro\n"), Variables{WaylandDisplay: "a#b:c"})
	if err != nil || p.Mounts[0].Path != "/run/a#b:c" {
		t.Errorf("got %v, %v", p.Mounts, err)
	}
}

// The expansion changes only mount paths and entrypoint commands.
func TestVariablesOnlyInMountsAndCommands(t *testing.T) {
	const text = "# ${masen.Foo}\nmounts:\n  ${masen.WorkingDirectory}/m: ro # ${masen.Foo}\n" +
		"entrypoints:\n  - name: n\n    description: ${masen.WorkingDirectory}\n    command: [echo, \"${masen.WorkingDirectory}\", \"${masen.UserID}\"]\n"
	p, err := Parse([]byte(text), Variables{WorkingDir: "/w", UserID: 7})
	if err != nil {
		t.Fatal(err)
	}
	ep := p.Entrypoints[0]
	if p.Mounts[0].Path != "/w/m" || !slices.Equal(ep.Command, []string{"echo", "/w", "7"}) ||
		ep.Description != "${masen.WorkingDirectory}" {
		t.Errorf("got %+v", p)
	}
}

// The allow and env keys keep their text. A variable there fails the value
// check, and the expansion does not change it.
func TestVariablesStayInAllowAndEnv(t *testing.T) {
	for _, text := range []string{"allow: [\"${masen.UserID}.example.com\"]\n", "env: [\"${masen.UserID}\"]\n"} {
		err := parseAndPrepare(text, Variables{UserID: 7})
		if err == nil || !strings.Contains(err.Error(), "${masen.UserID}") {
			t.Errorf("%q: got %v", text, err)
		}
	}
}

func TestVariablesExpandedPathsAreResolved(t *testing.T) {
	p, err := Parse([]byte("mounts:\n  ${masen.WorkingDirectory}/x: ro\n"), Variables{WorkingDir: "/home/you/p"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := prepareTop(Grants{Mounts: p.Mounts}, "/home/you", "/home/you/p"); err != nil {
		t.Error(err)
	}
}

func TestClaudeName(t *testing.T) {
	for in, want := range map[string]string{
		"/home/you/src/myproject": "-home-you-src-myproject",
		"/a/my_project.v2":        "-a-my-project-v2",
		"/a/b c":                  "-a-b-c",
		"/a/é":                    "-a--",
		"/a/日本":                   "-a---",
		"/a/B9":                   "-a-B9",
	} {
		if got := claudeName(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

// The same project file gives each directory its own paths. The error of a bad variable
// names the project file and the line.
func TestLoadExpandsForTheDir(t *testing.T) {
	home, dir := setup(t)
	const text = "mounts:\n  ${masen.WorkingDirectory}/x: ro\n  /run/user/${masen.UserID}/${masen.WaylandDisplay}: ro\n"
	host := Host{UserID: 1234, WaylandDisplay: "wayland-1"}
	for _, directory := range []string{"/work/a", "/work/b:c"} {
		write(t, filepath.Join(dir, FileName(directory)), text, 0o600)
		r, err := Load(home, directory, host)
		if err != nil || r.File.Mounts[0].Path != directory+"/x" || r.File.Mounts[1].Path != "/run/user/1234/wayland-1" {
			t.Errorf("%s: got %+v, %v", directory, r.File.Mounts, err)
		}
	}
	bad := filepath.Join(dir, FileName("/work/bad"))
	write(t, bad, "mounts:\n  a: ro\n  ${masen.Foo}: ro\n", 0o600)
	_, err := Load(home, "/work/bad", host)
	if err == nil || !strings.HasPrefix(err.Error(), bad+": line 3: unknown variable ${masen.Foo}. ") {
		t.Errorf("got %v", err)
	}
}

// The decoder refuses an alias for a command, a command word or an entrypoint.
// The error has a line number. The refusal occurs before the expansion, so the
// expansion never sees an alias.
func TestVariablesAliasInEntrypointsIsRefused(t *testing.T) {
	for text, want := range map[string]string{
		"entrypoints:\n  - name: a\n    command: &c [echo, \"${masen.Foo}\"]\n  - name: b\n    command: *c\n": "line 5: entrypoint command must be a non-empty list of strings",
		"entrypoints:\n  - name: a\n    command: [&w echo, *w]\n":                                             "line 3: entrypoint command must be a non-empty list of strings",
		"entrypoints:\n  - &e {name: a, command: [x]}\n  - *e\n":                                              "line 3: an entrypoint must be a mapping with name, command and optional description",
	} {
		if _, err := Parse([]byte(text), Variables{}); err == nil || err.Error() != want {
			t.Errorf("%q: got %v, want %q", text, err, want)
		}
	}
	// The same command, written in place, expands. Its error has a line.
	_, err := Parse([]byte("entrypoints:\n  - name: a\n    command: [echo, \"${masen.Foo}\"]\n"), Variables{})
	if err == nil || !strings.HasPrefix(err.Error(), "line 3: unknown variable") {
		t.Errorf("got %v", err)
	}
}

// The decoder refuses a mount mode that is an alias, before the expansion. The
// lookup of a line does not panic for a missing node.
func TestVariablesAliasInMountsAndMissingNodes(t *testing.T) {
	_, err := Parse([]byte("mounts: {a: &r ro, b: *r, \"${masen.Foo}\": ro}\n"), Variables{})
	if err == nil || !strings.Contains(err.Error(), `the mode of "b" must be a plain string`) {
		t.Errorf("got %v", err)
	}
	if _, err := Parse([]byte("mounts: &m {\"${masen.Foo}\": ro}\nallow: *m\n"), Variables{}); err == nil {
		t.Error("an alias for allow: no error")
	}
	var empty *yaml.Node
	if got := child(empty, 3).Line; got != 0 {
		t.Errorf("line %d", got)
	}
	n := &yaml.Node{Kind: yaml.SequenceNode, Line: 5}
	if got := child(n, 4); got != n || child(n, -1) != n {
		t.Error("an index out of range must give the parent node")
	}
	if mapValue(n, "x") != nil || mapValue(nil, "x") != nil {
		t.Error("no mapping must give nil")
	}
}

// A profile can use an alias for its whole mounts mapping. The variables in the
// mapping are expanded for each use.
func TestVariablesProfileMountsAlias(t *testing.T) {
	text := "mounts: &m {\"${masen.WorkingDirectory}/a\": ro}\nprofiles:\n  - name: p\n    mounts: *m\n"
	p, err := Parse([]byte(text), Variables{WorkingDir: "/work"})
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Profiles[0].Mounts; len(got) != 1 || got[0].Path != "/work/a" {
		t.Errorf("profile mounts = %+v", got)
	}
}

// An error has the line of its value. If a YAML merge gave the value, the line
// is unknown and the error has no line.
func TestErrorsWithAndWithoutLines(t *testing.T) {
	tests := []struct{ name, text, want string }{
		{"use", "profiles:\n  - name: git\nentrypoints:\n  - name: a\n    command: [x]\n    use: [nope]\n", "line 6: entrypoint"},
		{"mount", "mounts:\n  \"${masen.Foo}\": ro\n", "line 2: unknown variable"},
		{"command", "entrypoints:\n  - name: a\n    command: [x, \"${masen.Foo}\"]\n", "line 3: unknown variable"},
		{"merged mount", "<<: {mounts: {\"${masen.Foo}/a\": ro}}\n", "unknown variable"},
		{"merged command", "<<: {entrypoints: [{name: a, command: [\"${masen.Foo}\"]}]}\n", "unknown variable"},
		{"merged use", "<<: {entrypoints: [{name: a, command: [x], use: [nope]}]}\n", "entrypoint"},
	}
	for _, tt := range tests {
		_, err := Parse([]byte(tt.text), Variables{})
		if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%s: got %v, want prefix %q", tt.name, err, tt.want)
		}
	}
}
