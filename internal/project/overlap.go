package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// CheckOverlap refuses to start when the config directory is inside, contains or
// equals the working directory or an rw mount path. It runs also when the directory
// does not exist. It resolves symlinks as far as the paths exist, and this
// includes dangling symlinks.
func CheckOverlap(home, cwd string, rwPaths []string) error {
	dir, err := Dir(home)
	if err != nil {
		return err
	}
	pdir, err := resolve(dir)
	if err != nil {
		return err
	}
	check := func(p, what, fix string) error {
		if !filepath.IsAbs(p) {
			return fmt.Errorf("%s must be an absolute path, got %q", what, p)
		}
		r, err := resolve(p)
		if err != nil {
			return err
		}
		if within(pdir, r) || within(r, pdir) {
			return &Refusal{r, fmt.Sprintf("%s overlaps the config directory %s", what, pdir), fix}
		}
		return nil
	}
	if err := check(cwd, "the working directory", "run masen from a directory that doesn't contain or lie inside "+pdir); err != nil {
		return err
	}
	for _, p := range rwPaths {
		if err := check(p, "the rw mount "+p, "mount ~/.config ro or overlay instead of rw"); err != nil {
			return err
		}
	}
	return nil
}

// within reports whether p equals base or is below it, on a path boundary.
func within(base, p string) bool {
	if base == p || base == "/" {
		return true
	}
	return strings.HasPrefix(p, base+"/")
}

// resolve evaluates the symlinks on the longest existing prefix of p and appends
// the rest without change.
func resolve(p string) (string, error) {
	pending := strings.Split(filepath.Clean(p), "/")
	cur, links := "/", 0
	for len(pending) > 0 {
		c := pending[0]
		pending = pending[1:]
		switch c {
		case "", ".":
			continue
		case "..":
			cur = filepath.Dir(cur)
			continue
		}
		next := filepath.Join(cur, c)
		fi, err := os.Lstat(next)
		if err != nil || fi.Mode()&os.ModeSymlink == 0 {
			cur = next
			continue
		}
		if links++; links > 40 {
			return "", &Refusal{p, "too many levels of symbolic links", "remove the symlink loop"}
		}
		t, err := os.Readlink(next)
		if err != nil {
			return "", errors.Join(fmt.Errorf("%s: cannot read symlink", next), err)
		}
		if filepath.IsAbs(t) {
			cur = "/"
		}
		pending = append(strings.Split(t, "/"), pending...)
	}
	return cur, nil
}
