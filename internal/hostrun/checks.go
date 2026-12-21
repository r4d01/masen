package hostrun

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/r4d01/masen/internal/project"
	"github.com/r4d01/masen/internal/spec"
)

var unsafeCwds = []string{"/", "/usr", "/etc", "/proc", "/dev", "/sys", "/run", "/tmp"}

// checkCwd rejects a system directory, $HOME and its ancestors as the current
// directory. cwd is the physical working directory.
func checkCwd(cwd, home string) error {
	refuse := func(why string) error {
		return &project.Refusal{Path: cwd, Problem: "the working directory " + why, Fix: "run masen from a directory below your home"}
	}
	for _, u := range unsafeCwds {
		if cwd == u {
			return refuse("is a system directory")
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
			return refuse("is your home directory or contains it")
		}
	}
	return nil
}

// checkExecutable rejects an executable that the sandbox can replace: its
// path is in cwd or in an rw path.
func checkExecutable(name, path, cwd string, rw []string) error {
	for _, w := range append([]string{cwd}, rw...) {
		if within(w, path) {
			return &project.Refusal{
				Path:    path,
				Problem: name + " lies inside " + w + ", where the sandbox can replace it",
				Fix:     "install " + name + " outside the working directory and every rw mount, for example in ~/.local/bin",
			}
		}
	}
	return nil
}

// rwPaths returns the different sources of the rw mounts, except the current
// directory. The checks get the working directory as their own argument.
func rwPaths(cwd string, s spec.Spec) []string {
	var out []string
	for _, m := range s.Mounts {
		if m.Mode == spec.ModeRW && m.Source != cwd && !slices.Contains(out, m.Source) {
			out = append(out, m.Source)
		}
	}
	return out
}

// within reports whether p is equal to base or is below it, on a path
// boundary.
func within(base, p string) bool {
	if base == p || base == "/" {
		return true
	}
	return strings.HasPrefix(p, base+"/")
}

// prepareProject checks a project file before a run and after a save. It returns
// the prepared values. home is the home directory. cwd is the physical project
// directory.
// First, it reports the value errors of spec.Prepare. Then it checks that the
// project and the rw mounts are outside the config directory. This check
// follows existing symlinks.
func prepareProject(p project.File, home, cwd string) (spec.Prepared, error) {
	top := spec.Source{Origin: spec.OriginProject, Mounts: p.Mounts, Ports: p.Ports, Allow: p.Allow, Env: p.Env}
	prepared, err := spec.PrepareSources([]spec.Source{top}, home, cwd)
	if err != nil {
		return spec.Prepared{}, err
	}
	var rw []string
	for _, m := range prepared.Mounts {
		if m.Mode == spec.ModeRW {
			rw = append(rw, m.Dest)
		}
	}
	if err := project.CheckOverlap(home, cwd, rw); err != nil {
		return spec.Prepared{}, err
	}
	return prepared, nil
}
