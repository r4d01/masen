package hostrun

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/r4d01/masen/internal/spec"
)

func TestCheckCwd(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home", "u")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(home, link); err != nil {
		t.Fatal(err)
	}
	bad := []string{"/", "/usr", "/etc", "/proc", "/dev", "/sys", "/run", "/tmp", home, filepath.Dir(home), filepath.Join(base, "home"), base}
	for _, c := range bad {
		err := checkCwd(c, home)
		if err == nil {
			t.Errorf("checkCwd(%q) accepted", c)
		} else if !strings.Contains(err.Error(), c) || !strings.Contains(err.Error(), "Fix:") {
			t.Errorf("checkCwd(%q) error = %v", c, err)
		}
	}
	// $HOME is given through a symlink: the check also rejects the resolved
	// home.
	// home.
	if err := checkCwd(home, link); err == nil {
		t.Error("cwd equal to the resolved HOME accepted")
	}
	for _, c := range []string{filepath.Join(home, "proj"), "/usr/src", "/tmp/x"} {
		if err := checkCwd(c, home); err != nil {
			t.Errorf("checkCwd(%q) = %v", c, err)
		}
	}
}

func TestCheckExecutable(t *testing.T) {
	rw := []string{"/rw"}
	for _, p := range []string{"/p/bin/bwrap", "/rw/x", "/rw", "/p"} {
		if err := checkExecutable("bwrap", p, "/p", rw); err == nil {
			t.Errorf("%s accepted", p)
		} else if !strings.Contains(err.Error(), p) || !strings.Contains(err.Error(), ".local/bin") {
			t.Errorf("error = %v", err)
		}
	}
	for _, p := range []string{"/pp/bwrap", "/rwx/bwrap", "/usr/bin/bwrap"} {
		if err := checkExecutable("bwrap", p, "/p", rw); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
}

func TestRwPaths(t *testing.T) {
	s := spec.Spec{Mounts: []spec.Mount{
		{Source: "/a", Mode: spec.ModeRO},
		{Source: "/b", Mode: spec.ModeRW},
		{Source: "/c", Mode: spec.ModeRW, SelfBind: true},
		{Source: "/d", Mode: spec.ModeOverlay},
		{Source: "/cwd", Mode: spec.ModeRW},
		{Source: "/b", Mode: spec.ModeRW},
	}}
	got := strings.Join(rwPaths("/cwd", s), " ")
	if got != "/b /c" {
		t.Errorf("rwPaths = %q", got)
	}
}
