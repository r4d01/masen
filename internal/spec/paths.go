package spec

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// absolute makes a configured path absolute but does not clean it, so the
// result keeps ".." and "." as the user wrote them. "~" and "~/x" use home. A
// relative path uses cwd. "~user" is not supported.
func absolute(p, home, cwd string) (string, error) {
	switch {
	case p == "":
		return "", fmt.Errorf("empty path")
	case p == "~":
		return home, nil
	case strings.HasPrefix(p, "~/"):
		return home + "/" + p[2:], nil
	case p[0] == '~':
		return "", fmt.Errorf("%q: only ~ and ~/ are supported, not ~user", p)
	case path.IsAbs(p):
		return p, nil
	}
	return cwd + "/" + p, nil
}

// expand makes a configured path absolute and clean.
func expand(p, home, cwd string) (string, error) {
	abs, err := absolute(p, home, cwd)
	if err != nil {
		return "", err
	}
	return path.Clean(abs), nil
}

// hasDotDot reports whether an absolute path has a ".." component.
func hasDotDot(abs string) bool {
	return slices.Contains(strings.Split(abs, "/"), "..")
}

// refusedReason returns the reason why masen cannot mount a cleaned destination, or "".
func refusedReason(dest string) string {
	switch {
	case dest == "/":
		return "it would replace the whole sandbox view"
	case dest == "/proc" || strings.HasPrefix(dest, "/proc/"):
		return "the sandbox has its own /proc"
	case dest == "/dev":
		return "the sandbox has a minimal /dev (paths below /dev are allowed)"
	case dest == "/tmp":
		return "/tmp is a private in-memory directory in the sandbox; mounting it would expose the host's /tmp (paths below /tmp are allowed)"
	case dest == "/run":
		return "/run is a private in-memory directory in the sandbox; mounting it would expose the host's /run and its sockets (paths below /run are allowed)"
	case dest == "/run/masen" || strings.HasPrefix(dest, "/run/masen/"):
		return "masen's own binary lives there"
	case dest == "/etc/ssh/ssh_config":
		return "masen generates this file"
	}
	if IsDevNode(dest) {
		return "the sandbox's own /dev node, built by bubblewrap"
	}
	return ""
}

// inside reports whether p is a strict descendant of root (both clean).
func inside(p, root string) bool {
	if root == "/" {
		return p != "/"
	}
	return strings.HasPrefix(p, root+"/")
}

func depth(p string) int {
	if p == "/" {
		return 0
	}
	return strings.Count(p, "/")
}

// Spelling is one way that a source wrote the path of a mount.
type Spelling struct {
	Path   string // as written
	Abs    string // absolute, not cleaned
	Origin Origin
}

// ResolvedMount is a mount entry with its mode parsed, its path expanded and
// the list that it came from. Spellings holds each different way that the
// entries with this Dest and mode wrote the path, the first one first. Build
// checks each spelling, because the system can resolve a path with ".." to
// another file than the clean Dest.
type ResolvedMount struct {
	MountEntry
	Origin    Origin
	Dest      string
	Spellings []Spelling
}

// resolveMounts parses the modes of the entries and expands each path against
// home and cwd. It adds the result to prev, the mounts that were resolved
// before. It refuses a path that masen cannot mount. An entry that resolves to
// the same path and has the same mode as an earlier entry merges with it; the
// earlier entry stays and gets the new spelling of the path, if it is new.
// With a different mode it is an error that names the origin of both entries.
// It never changes prev or the slices in it. home and cwd must be clean
// absolute paths.
func resolveMounts(prev []ResolvedMount, entries []MountEntry, origin Origin, home, cwd string) ([]ResolvedMount, error) {
	out := slices.Clone(prev)
	index := map[string]int{}
	for i, rm := range out {
		index[rm.Dest] = i
	}
	for _, e := range entries {
		mode, err := ParseMode(string(e.Mode))
		if err != nil {
			return nil, fmt.Errorf("mount %q: %v", e.Path, err)
		}
		abs, err := absolute(e.Path, home, cwd)
		if err != nil {
			return nil, fmt.Errorf("mount %s", err)
		}
		dest := path.Clean(abs)
		if why := refusedReason(dest); why != "" {
			return nil, fmt.Errorf("mount %q is refused (%s): %s", e.Path, dest, why)
		}
		sp := Spelling{e.Path, abs, origin}
		i, dup := index[dest]
		if !dup {
			index[dest] = len(out)
			out = append(out, ResolvedMount{MountEntry{e.Path, mode}, origin, dest, []Spelling{sp}})
			continue
		}
		earlier := out[i]
		if earlier.Mode != mode {
			return nil, fmt.Errorf("mount %q (%s, %s) and %q (%s, %s) both resolve to %s with different modes; use one mode",
				earlier.Path, earlier.Origin, earlier.Mode, e.Path, origin, mode, dest)
		}
		if !slices.ContainsFunc(earlier.Spellings, func(o Spelling) bool { return o.Abs == abs }) {
			// Clip makes append copy, so the slice of prev stays as it is.
			earlier.Spellings = append(slices.Clip(earlier.Spellings), sp)
			out[i] = earlier
		}
	}
	return out, nil
}
