package hostrun

import (
	"fmt"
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

// preparedFile holds the prepared grants of a project file: the top level, which
// "masen PROGRAM" gets, and one result for each entrypoint, by its name.
type preparedFile struct {
	top         spec.Prepared
	entrypoints map[string]spec.Prepared
}

// forEntrypoint returns the grants of a run. An empty name is a program from
// the command line, which gets only the top level.
func (pf preparedFile) forEntrypoint(name string) spec.Prepared {
	if name == "" {
		return pf.top
	}
	return pf.entrypoints[name]
}

// prepareProject checks a project file before a run and after a save. It
// prepares the top level, each profile alone and each entrypoint, in this
// order, so an invalid value in a profile shows on save also when no
// entrypoint uses it. A conflict between sources is an error only of the
// entrypoint that combines them. home is the home directory. cwd is the
// physical working directory. The error of a profile starts with "profile
// NAME: " and the error of an entrypoint with "entrypoint NAME: ".
func prepareProject(f project.File, home, cwd string) (preparedFile, error) {
	top := spec.Source{Origin: spec.OriginProject, Mounts: f.Mounts, Ports: f.Ports, Allow: f.Allow, Env: f.Env}
	pf := preparedFile{entrypoints: map[string]spec.Prepared{}}
	var err error
	if pf.top, err = prepareSources([]spec.Source{top}, home, cwd); err != nil {
		return preparedFile{}, err
	}
	profiles := make(map[string]spec.Source, len(f.Profiles))
	for _, p := range f.Profiles {
		src := spec.Source{Origin: spec.ProfileOrigin(p.Name), Mounts: p.Mounts, Ports: p.Ports, Allow: p.Allow, Env: p.Env}
		if _, err := prepareSources([]spec.Source{src}, home, cwd); err != nil {
			return preparedFile{}, fmt.Errorf("profile %s: %w", p.Name, err)
		}
		profiles[p.Name] = src
	}
	for _, ep := range f.Entrypoints {
		sources := []spec.Source{top}
		for _, name := range ep.Use {
			src, ok := profiles[name]
			if !ok {
				return preparedFile{}, fmt.Errorf("entrypoint %s: no profile %q", ep.Name, name)
			}
			sources = append(sources, src)
		}
		if pf.entrypoints[ep.Name], err = prepareSources(sources, home, cwd); err != nil {
			return preparedFile{}, fmt.Errorf("entrypoint %s: %w", ep.Name, err)
		}
	}
	return pf, nil
}

// prepareSources merges the sources with spec.PrepareSources. Then it checks that
// the rw mounts are outside the config directory. This check follows existing
// symlinks.
func prepareSources(sources []spec.Source, home, cwd string) (spec.Prepared, error) {
	prepared, err := spec.PrepareSources(sources, home, cwd)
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
