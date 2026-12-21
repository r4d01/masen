package spec

import (
	"slices"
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
			_, err := prepareTop(nil, nil, tc.allow, tc.env, tc.home, "/home/u/proj")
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
		{name: "dup rel/abs", project: []MountEntry{m("x", "ro"), m("/home/u/proj/x", "rw")}, want: `mount "x" (top level, ro) and "/home/u/proj/x" (top level, rw) both resolve to /home/u/proj/x with different modes; use one mode`},
		{name: "dup across origins", project: []MountEntry{m("x", "")}, cli: []MountEntry{m("/home/u/proj/x", "rw")}, want: `mount "x" (top level, ro) and "/home/u/proj/x" (command line, rw)`},
		{name: "same mode merges", project: []MountEntry{m("x", "")}, cli: []MountEntry{m("/home/u/proj/x", "ro")}},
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
	_, err := prepareTop(m, []string{"abc"}, []string{"bad host:"}, []string{"HOME"}, "/home/u", "/home/u/proj")
	if err == nil || !strings.Contains(err.Error(), "allow entry") {
		t.Errorf("allow first: %v", err)
	}
	_, err = prepareTop(m, []string{"abc"}, nil, []string{"HOME"}, "/home/u", "/home/u/proj")
	if err == nil || !strings.Contains(err.Error(), "port \"abc\"") {
		t.Errorf("ports before env: %v", err)
	}
	_, err = prepareTop(m, nil, nil, []string{"HOME"}, "/home/u", "/home/u/proj")
	if err == nil || !strings.Contains(err.Error(), "set by masen") {
		t.Errorf("env before mounts: %v", err)
	}
}

func TestPrepareKeepsParsedValues(t *testing.T) {
	p, err := prepareTop([]MountEntry{{"x", ""}}, []string{"3000"}, []string{"example.com"}, []string{"K"}, "/home/u/", "/home/u/proj")
	if err != nil {
		t.Fatal(err)
	}
	if p.Home != "/home/u" || len(p.Allow) != 1 || len(p.Ports) != 1 || p.Ports[0].Origin != OriginProject ||
		len(p.Mounts) != 1 || p.Mounts[0].Dest != "/home/u/proj/x" || p.Mounts[0].Mode != ModeRO {
		t.Errorf("%+v", p)
	}
	if _, err := prepareTop(nil, nil, nil, nil, "/home/u", "proj"); err == nil {
		t.Error("relative cwd accepted")
	}
}

func TestPrepareSourcesMerge(t *testing.T) {
	top := Source{
		Origin: OriginProject,
		Mounts: []MountEntry{{"/data", ModeRO}},
		Ports:  []string{"3000"},
		Allow:  []string{"github.com:443"},
		Env:    []string{"TOKEN"},
	}
	prof := Source{
		Origin: ProfileOrigin("claude"),
		Mounts: []MountEntry{{"/data", ModeRO}, {"/extra", ModeRW}},
		Ports:  []string{"127.0.0.1:3000:3000", "4000"},
		Allow:  []string{"github.com:443", "example.com"},
		Env:    []string{"TOKEN", "OTHER"},
	}
	p, err := PrepareSources([]Source{top, prof}, "/home/u", "/home/u/proj")
	if err != nil {
		t.Fatal(err)
	}
	var mounts []string
	for _, m := range p.Mounts {
		mounts = append(mounts, m.Dest+"/"+m.Origin.String())
	}
	if want := []string{"/data/top level", "/extra/profile claude"}; !slices.Equal(mounts, want) {
		t.Errorf("mounts %v, want %v", mounts, want)
	}
	var ports []string
	for _, port := range p.Ports {
		ports = append(ports, port.Entry+"/"+port.Origin.String())
	}
	if want := []string{"3000/top level", "4000/profile claude"}; !slices.Equal(ports, want) {
		t.Errorf("ports %v, want %v", ports, want)
	}
	var allow []string
	for _, e := range p.Allow {
		allow = append(allow, e.Raw+"/"+e.Origin.String())
	}
	if want := []string{"github.com:443/top level", "example.com/profile claude"}; !slices.Equal(allow, want) {
		t.Errorf("allow %v, want %v", allow, want)
	}
	var env []string
	for _, k := range p.EnvKeys {
		env = append(env, k.Name+"/"+k.Origin.String())
	}
	if want := []string{"TOKEN/top level", "OTHER/profile claude"}; !slices.Equal(env, want) {
		t.Errorf("env %v, want %v", env, want)
	}
}

func TestPrepareSourcesConflicts(t *testing.T) {
	top := Source{Origin: OriginProject, Mounts: []MountEntry{{"/data", ModeRO}}, Ports: []string{"3000"}}
	tests := []struct {
		name string
		prof Source
		want string
	}{
		{"mode", Source{Origin: ProfileOrigin("a"), Mounts: []MountEntry{{"/data", ModeRW}}},
			`mount "/data" (top level, ro) and "/data" (profile a, rw) both resolve to /data with different modes; use one mode`},
		{"port", Source{Origin: ProfileOrigin("b"), Ports: []string{"0.0.0.0:3000:3000"}},
			`port "3000" (top level) and "0.0.0.0:3000:3000" (profile b) both use host port 3000 with different values; remove one or choose another host port`},
		{"two profiles", Source{Origin: ProfileOrigin("a"), Ports: []string{"4000"}}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := PrepareSources([]Source{top, tc.prof}, "/home/u", "/home/u/proj")
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || err.Error() != tc.want {
				t.Fatalf("error = %v, want %s", err, tc.want)
			}
		})
	}
	two := []Source{
		{Origin: ProfileOrigin("a"), Ports: []string{"5000:3000"}},
		{Origin: ProfileOrigin("b"), Ports: []string{"5000:4000"}},
	}
	_, err := PrepareSources(two, "/home/u", "/home/u/proj")
	if err == nil || !strings.Contains(err.Error(), "(profile a) and") || !strings.Contains(err.Error(), "(profile b)") {
		t.Errorf("two profiles: %v", err)
	}
}

// prepareTop prepares the top level only, as one source.
func prepareTop(mounts []MountEntry, ports, allow, envKeys []string, home, cwd string) (Prepared, error) {
	top := Source{Origin: OriginProject, Mounts: mounts, Ports: ports, Allow: allow, Env: envKeys}
	return PrepareSources([]Source{top}, home, cwd)
}
