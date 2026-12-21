package profile

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/r4d01/masen/internal/spec"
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
	const notName = ", not a socket name. Write the socket path in the profile instead"
	const control = ", which has a control character. Write the socket path in the profile instead"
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
	// Characters that YAML reads differently are fine: the value is not YAML.
	p, err := Parse([]byte("mounts:\n  /run/${masen.WaylandDisplay}: ro\n"), Variables{WaylandDisplay: "a#b:c"})
	if err != nil || p.Mounts[0].Path != "/run/a#b:c" {
		t.Errorf("got %v, %v", p.Mounts, err)
	}
}

// Only mount paths and entrypoint commands are expanded.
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

// allow and env keep their text, so a variable there fails the value check
// and is not expanded.
func TestVariablesStayInAllowAndEnv(t *testing.T) {
	for _, text := range []string{"allow: [\"${masen.UserID}.example.com\"]\n", "env: [\"${masen.UserID}\"]\n"} {
		_, err := Parse([]byte(text), Variables{UserID: 7})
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
	if _, err := spec.ResolveMounts(p.Mounts, nil, "/home/you", "/home/you/p"); err != nil {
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

// The same profile gives each folder its own paths, and the error of a bad
// variable names the profile file and the line.
func TestLoadExpandsForTheFolder(t *testing.T) {
	home, dir := setup(t)
	const text = "mounts:\n  ${masen.WorkingDirectory}/x: ro\n  /run/user/${masen.UserID}/${masen.WaylandDisplay}: ro\n"
	host := Host{UserID: 1234, WaylandDisplay: "wayland-1"}
	for _, folder := range []string{"/work/a", "/work/b:c"} {
		write(t, filepath.Join(dir, FileName(folder)), text, 0o600)
		r, err := Load(home, folder, host)
		if err != nil || r.Profile.Mounts[0].Path != folder+"/x" || r.Profile.Mounts[1].Path != "/run/user/1234/wayland-1" {
			t.Errorf("%s: got %+v, %v", folder, r.Profile.Mounts, err)
		}
	}
	bad := filepath.Join(dir, FileName("/work/bad"))
	write(t, bad, "mounts:\n  a: ro\n  ${masen.Foo}: ro\n", 0o600)
	_, err := Load(home, "/work/bad", host)
	if err == nil || !strings.HasPrefix(err.Error(), bad+": line 3: unknown variable ${masen.Foo}. ") {
		t.Errorf("got %v", err)
	}
}
