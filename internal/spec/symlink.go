package spec

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"
)

// link is a symlink that the resolution of a configured path met.
type link struct {
	lit    string // its path as written (clean, absolute); empty for a link inside a target
	phys   string // its place on the host: resolved parent plus name
	target string
}

// notExistError reports a missing component of a configured path.
type notExistError string

func (e notExistError) Error() string { return string(e) + " does not exist" }

// notDirError reports a component that is not a directory, but that the path
// uses as one.
type notDirError string

func (e notDirError) Error() string { return string(e) + " is not a directory" }

// maxLinks is the number of symlinks that one resolution can follow (as Linux).
const maxLinks = 40

// part is a path component that masen must still resolve. orig marks the
// components of the configured path itself, not those of the target of a link.
type part struct {
	name string
	orig bool
}

func parts(p string, orig bool) []part {
	var out []part
	for _, c := range strings.Split(p, "/") {
		out = append(out, part{c, orig})
	}
	return out
}

// resolve walks the absolute path p component by component, as the system
// does: "..", "." and empty components (a double or trailing slash) all need a
// directory before them. "." and ".." also need the search permission for that
// directory. p can have ".." and need not be clean. It uses only
// Lstat and Readlink on paths that are already resolved. It returns the final
// resolved path, its Lstat result and each symlink that it met, also those
// inside targets and in chains.
func resolve(f fsys, p string) (string, fs.FileInfo, []link, error) {
	var links []link
	resolved, lit := "/", "/"
	isDir := true // resolved is a directory
	rest := parts(p, true)
	hops := 0
	for len(rest) > 0 {
		c := rest[0]
		rest = rest[1:]
		if c.orig {
			lit = path.Join(lit, c.name)
		}
		if !isDir {
			return "", nil, nil, notDirError(resolved)
		}
		switch c.name {
		case "":
			continue
		case ".", "..":
			// Lstat of "dir/." makes Linux check the search permission of
			// dir, as it does before "." or "..". A clean path would hide it.
			if _, err := f.Lstat(strings.TrimSuffix(resolved, "/") + "/."); err != nil {
				return "", nil, nil, err
			}
			if c.name == ".." {
				resolved = path.Dir(resolved)
			}
			continue
		}
		next := path.Join(resolved, c.name)
		fi, err := f.Lstat(next)
		if err != nil {
			if os.IsNotExist(err) {
				return "", nil, nil, notExistError(next)
			}
			return "", nil, nil, err
		}
		if fi.Mode()&fs.ModeSymlink == 0 {
			resolved, isDir = next, fi.IsDir()
			continue
		}
		if hops++; hops > maxLinks {
			return "", nil, nil, errors.New("too many levels of symbolic links")
		}
		t, err := f.Readlink(next)
		if err != nil {
			return "", nil, nil, err
		}
		l := link{phys: next, target: t}
		if c.orig {
			l.lit = lit
		}
		links = append(links, l)
		if path.IsAbs(t) {
			resolved = "/"
		}
		rest = append(parts(t, false), rest...)
	}
	fi, err := f.Lstat(resolved)
	if err != nil {
		return "", nil, nil, err
	}
	return resolved, fi, links, nil
}

// checkLinks refuses a symlink that is inside a writable root, because the
// agent could have planted it. dest is the configured path of the entry. The
// error names it for links in a target.
func checkLinks(entry, dest string, links []link, roots []string) error {
	for _, l := range links {
		for _, r := range roots {
			switch {
			case l.lit != "" && (inside(l.lit, r) || inside(l.phys, r)):
				return fmt.Errorf("%s: %s is a symlink to %s inside the writable directory %s; "+
					"remove the symlink or mount the target path directly", entry, l.lit, l.target, r)
			case l.lit == "" && inside(l.phys, r):
				return fmt.Errorf("%s: %s (reached through %s) is a symlink to %s inside the writable directory %s; "+
					"remove the symlink or mount the target path directly", entry, l.phys, dest, l.target, r)
			}
		}
	}
	return nil
}
