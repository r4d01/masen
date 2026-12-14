package spec

import (
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	m := func(p string, mode Mode) MountEntry { return MountEntry{p, mode} }
	tests := []struct {
		name   string
		mounts []MountEntry
		allow  []string
		env    []string
		home   string
		want   string // "" means no error
	}{
		{name: "empty", home: "/home/u"},
		{name: "bad mode", mounts: []MountEntry{m("/x", "rwx")}, home: "/home/u", want: `mount "/x": unknown mount mode`},
		{name: "bad allow", allow: []string{"bad host:"}, home: "/home/u", want: "bad"},
		{name: "bare ipv6", allow: []string{"2001:db8::1"}, home: "/home/u", want: "2001:db8::1"},
		{name: "invalid env", env: []string{"1X"}, home: "/home/u", want: `env name "1X" is not a valid`},
		{name: "masen env", env: []string{"HOME"}, home: "/home/u", want: "set by masen itself"},
		{name: "tilde user", mounts: []MountEntry{m("~bob/x", "")}, home: "/home/u", want: "not ~user"},
		{name: "empty path", mounts: []MountEntry{m("", "")}, home: "/home/u", want: "empty path"},
		{name: "dup abs/tilde", mounts: []MountEntry{m("~/x", ""), m("/home/u/x", "rw")}, home: "/home/u", want: "both resolve to /home/u/x"},
		{name: "dup rel", mounts: []MountEntry{m("secrets", "hide"), m("./secrets/", "")}, home: "/home/u", want: "both resolve to secrets"},
		{name: "rel vs abs", mounts: []MountEntry{m("x", ""), m("/home/u/proj/x", "")}, home: "/home/u"},
		{name: "proc", mounts: []MountEntry{m("/proc/1", "")}, home: "/home/u", want: "own /proc"},
		{name: "tilde escape", mounts: []MountEntry{m("~/../../proc", "")}, home: "/home/u", want: "refused (/proc)"},
		{name: "run masen", mounts: []MountEntry{m("/run/masen", "")}, home: "/home/u", want: "masen's own binary"},
		{name: "ssh_config", mounts: []MountEntry{m("/etc/ssh/ssh_config", "")}, home: "/home/u", want: "masen generates"},
		{name: "double slash", mounts: []MountEntry{m("//", "")}, home: "/home/u", want: "whole sandbox view"},
		{name: "rel dotdot proc", mounts: []MountEntry{m("../../proc", "")}, home: "/home/u"},
		{name: "missing path", mounts: []MountEntry{m("/does/not/exist", "rw")}, home: "/home/u"},
		{name: "next to refused", mounts: []MountEntry{m("/dev/kvm", ""), m("/run/user/1000/x", ""), m("/tmp/x", "")}, home: "/home/u"},
		{name: "dev anywhere", mounts: []MountEntry{m("~/x", ModeDev), m("/dev/ttyACM0", ModeDev)}, home: "/home/u"},
		{name: "dev null dev", mounts: []MountEntry{m("/dev/null", ModeDev)}, home: "/home/u", want: "refused (/dev/null)"},
		{name: "dev dotted", mounts: []MountEntry{m("/dev/./null", ModeRO)}, home: "/home/u", want: "refused (/dev/null)"},
		{name: "relative home", home: "home/u", want: "not an absolute path"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := Check(tc.mounts, nil, tc.allow, tc.env, tc.home)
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
