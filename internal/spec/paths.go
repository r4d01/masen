package spec

import (
	"fmt"
	"path"
	"strings"
)

// expand makes a configured path absolute and clean: "~" and "~/x" use home,
// relative paths use cwd. "~user" is not supported.
func expand(p, home, cwd string) (string, error) {
	switch {
	case p == "":
		return "", fmt.Errorf("empty path")
	case p == "~":
		return path.Clean(home), nil
	case strings.HasPrefix(p, "~/"):
		return path.Join(home, p[2:]), nil
	case p[0] == '~':
		return "", fmt.Errorf("%q: only ~ and ~/ are supported, not ~user", p)
	case path.IsAbs(p):
		return path.Clean(p), nil
	}
	return path.Join(cwd, p), nil
}

// refusedReason returns why a cleaned destination can't be mounted, or "".
func refusedReason(dest string) string {
	switch {
	case dest == "/":
		return "it would replace the whole sandbox view"
	case dest == "/proc" || strings.HasPrefix(dest, "/proc/"):
		return "the sandbox has its own /proc"
	case dest == "/dev":
		return "the sandbox has a minimal /dev (paths below /dev are allowed)"
	case dest == "/tmp":
		return "/tmp is a private in-memory folder in the sandbox; mounting it would expose the host's /tmp (paths below /tmp are allowed)"
	case dest == "/run":
		return "/run is a private in-memory folder in the sandbox; mounting it would expose the host's /run and its sockets (paths below /run are allowed)"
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

// ResolvedMount is a mount entry with its mode parsed, its path expanded and
// the list it came from.
type ResolvedMount struct {
	MountEntry
	Origin Origin
	Dest   string
}

// ResolveMounts parses the modes of the profile's entries and then the command
// line's, expands each path against home and cwd, and refuses a path that
// can't be mounted and two entries that resolve to the same path. The error
// names the origin of both entries of a duplicate. home and cwd must be clean
// absolute paths.
func ResolveMounts(profile, cli []MountEntry, home, cwd string) ([]ResolvedMount, error) {
	var out []ResolvedMount
	byDest := map[string]ResolvedMount{}
	sources := []struct {
		list   []MountEntry
		origin Origin
	}{{profile, OriginProfile}, {cli, OriginCLI}}
	for _, src := range sources {
		for _, e := range src.list {
			mode, err := ParseMode(string(e.Mode))
			if err != nil {
				return nil, fmt.Errorf("mount %q: %v", e.Path, err)
			}
			dest, err := expand(e.Path, home, cwd)
			if err != nil {
				return nil, fmt.Errorf("mount %s", err)
			}
			if why := refusedReason(dest); why != "" {
				return nil, fmt.Errorf("mount %q is refused (%s): %s", e.Path, dest, why)
			}
			if prev, dup := byDest[dest]; dup {
				return nil, fmt.Errorf("mount %q (%s) and %q (%s) both resolve to %s",
					prev.Path, prev.Origin, e.Path, src.origin, dest)
			}
			rm := ResolvedMount{MountEntry{e.Path, mode}, src.origin, dest}
			byDest[dest] = rm
			out = append(out, rm)
		}
	}
	return out, nil
}
