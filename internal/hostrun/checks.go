package hostrun

import (
	"path/filepath"
	"strings"

	"github.com/r4d01/masen/internal/profile"
	"github.com/r4d01/masen/internal/spec"
)

var unsafeCwds = []string{"/", "/usr", "/etc", "/proc", "/dev", "/sys", "/run", "/tmp"}

// checkCwd refuses system folders, $HOME and its ancestors as the current
// folder. cwd is the physical current folder.
func checkCwd(cwd, home string) error {
	refuse := func(why string) error {
		return &profile.Refusal{Path: cwd, Problem: "the current folder " + why, Fix: "run masen from a project folder"}
	}
	for _, u := range unsafeCwds {
		if cwd == u {
			return refuse("is a system folder")
		}
	}
	if !filepath.IsAbs(home) {
		return nil
	}
	homes := []string{filepath.Clean(home)}
	if r, err := filepath.EvalSymlinks(home); err == nil && r != homes[0] {
		homes = append(homes, r)
	}
	for _, h := range homes {
		if within(cwd, h) {
			return refuse("is your home folder or contains it")
		}
	}
	return nil
}

// checkExecutable refuses an executable the sandbox could replace: path lies
// in cwd or in an rw path.
func checkExecutable(name, path, cwd string, rw []string) error {
	for _, w := range append([]string{cwd}, rw...) {
		if within(w, path) {
			return &profile.Refusal{
				Path:    path,
				Problem: name + " lies inside " + w + ", where the sandbox can replace it",
				Fix:     "install " + name + " outside the project folder and every rw mount, for example in ~/.local/bin",
			}
		}
	}
	return nil
}

// rwPaths returns the current folder and the source of every rw mount.
func rwPaths(cwd string, s spec.Spec) []string {
	out := []string{cwd}
	for _, m := range s.Mounts {
		if m.Mode == spec.ModeRW {
			out = append(out, m.Source)
		}
	}
	return out
}

// within reports whether p equals base or lies below it, on a path boundary.
func within(base, p string) bool {
	if base == p || base == "/" {
		return true
	}
	return strings.HasPrefix(p, base+"/")
}
