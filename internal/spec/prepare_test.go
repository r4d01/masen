package spec

import (
	"strings"
	"testing"
)

func TestPrepare(t *testing.T) {
	tests := []struct {
		name  string
		allow []string
		env   []string
		home  string
		want  string // "" means no error
	}{
		{name: "empty", home: "/home/u"},
		{name: "bad allow", allow: []string{"bad host:"}, home: "/home/u", want: "bad"},
		{name: "bare ipv6", allow: []string{"2001:db8::1"}, home: "/home/u", want: "2001:db8::1"},
		{name: "invalid env", env: []string{"1X"}, home: "/home/u", want: `env name "1X" is not a valid`},
		{name: "masen env", env: []string{"HOME"}, home: "/home/u", want: "set by masen itself"},
		{name: "relative home", home: "home/u", want: "not an absolute path"},
		{name: "env name before reserved", env: []string{"1X", "HOME"}, home: "/home/u", want: `env name "1X" is not a valid`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Prepare(nil, nil, tc.allow, tc.env, tc.home, "/home/u/proj")
			if tc.want == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want fragment %q", err, tc.want)
			}
		})
	}
}

func TestResolveMounts(t *testing.T) {
	m := func(p string, mode Mode) MountEntry { return MountEntry{p, mode} }
	const home, cwd = "/home/u", "/home/u/proj"
	tests := []struct {
		name         string
		project, cli []MountEntry
		want         string // "" means no error
	}{
		{name: "empty"},
		{name: "bad mode", project: []MountEntry{m("/x", "rwx")}, want: `mount "/x": unknown mount mode`},
		{name: "tilde user", project: []MountEntry{m("~bob/x", "")}, want: "not ~user"},
		{name: "empty path", project: []MountEntry{m("", "")}, want: "empty path"},
		{name: "dup abs/tilde", project: []MountEntry{m("~/x", ""), m("/home/u/x", "rw")}, want: "both resolve to /home/u/x"},
		{name: "dup rel", project: []MountEntry{m("secrets", "hide"), m("./secrets/", "")}, want: "both resolve to /home/u/proj/secrets"},
		{name: "dup rel/abs", project: []MountEntry{m("x", "ro"), m("/home/u/proj/x", "rw")}, want: `mount "x" (project file) and "/home/u/proj/x" (project file) both resolve to /home/u/proj/x`},
		{name: "dup across origins", project: []MountEntry{m("x", "")}, cli: []MountEntry{m("/home/u/proj/x", "")}, want: `mount "x" (project file) and "/home/u/proj/x" (command line)`},
		{name: "rel is not abs elsewhere", project: []MountEntry{m("x", ""), m("/home/u/x", "")}},
		{name: "proc", project: []MountEntry{m("/proc/1", "")}, want: "own /proc"},
		{name: "tilde escape", project: []MountEntry{m("~/../../proc", "")}, want: "refused (/proc)"},
		{name: "rel dotdot proc", project: []MountEntry{m("../../../../proc", "")}, want: "refused (/proc)"},
		{name: "run masen", project: []MountEntry{m("/run/masen", "")}, want: "masen's own binary"},
		{name: "ssh_config", project: []MountEntry{m("/etc/ssh/ssh_config", "")}, want: "masen generates"},
		{name: "double slash", project: []MountEntry{m("//", "")}, want: "whole sandbox view"},
		{name: "dev null dev", project: []MountEntry{m("/dev/null", ModeDev)}, want: "refused (/dev/null)"},
		{name: "dev dotted", project: []MountEntry{m("/dev/./null", ModeRO)}, want: "refused (/dev/null)"},
		{name: "missing path", project: []MountEntry{m("/does/not/exist", "rw")}},
		{name: "next to refused", project: []MountEntry{m("/dev/kvm", ""), m("/run/user/1000/x", ""), m("/tmp/x", "")}},
		{name: "dev anywhere", project: []MountEntry{m("~/x", ModeDev), m("/dev/ttyACM0", ModeDev)}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			prev, err := resolveMounts(nil, tc.project, OriginProject, home, cwd)
			if err == nil {
				_, err = resolveMounts(prev, tc.cli, OriginCLI, home, cwd)
			}
			if tc.want == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want fragment %q", err, tc.want)
			}
		})
	}
}

func TestPrepareOrder(t *testing.T) {
	// The first error in this order wins: allow, env names, ports, env names of
	// masen, mounts.
	m := []MountEntry{{"/proc/1", ""}}
	_, err := Prepare(m, []string{"abc"}, []string{"bad host:"}, []string{"HOME"}, "/home/u", "/home/u/proj")
	if err == nil || !strings.Contains(err.Error(), "allow entry") {
		t.Errorf("allow first: %v", err)
	}
	_, err = Prepare(m, []string{"abc"}, nil, []string{"HOME"}, "/home/u", "/home/u/proj")
	if err == nil || !strings.Contains(err.Error(), "port \"abc\"") {
		t.Errorf("ports before env: %v", err)
	}
	_, err = Prepare(m, nil, nil, []string{"HOME"}, "/home/u", "/home/u/proj")
	if err == nil || !strings.Contains(err.Error(), "set by masen") {
		t.Errorf("env before mounts: %v", err)
	}
}

func TestPrepareKeepsParsedValues(t *testing.T) {
	p, err := Prepare([]MountEntry{{"x", ""}}, []string{"3000"}, []string{"example.com"}, []string{"K"}, "/home/u/", "/home/u/proj")
	if err != nil {
		t.Fatal(err)
	}
	if p.Home != "/home/u" || len(p.Allow) != 1 || len(p.Ports) != 1 || p.Ports[0].Origin != OriginProject ||
		len(p.Mounts) != 1 || p.Mounts[0].Dest != "/home/u/proj/x" || p.Mounts[0].Mode != ModeRO {
		t.Errorf("%+v", p)
	}
	if _, err := Prepare(nil, nil, nil, nil, "/home/u", "proj"); err == nil {
		t.Error("relative cwd accepted")
	}
}
