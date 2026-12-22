package spec

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// rootFS reads a file system below root, as the tests build it in a temporary
// directory. It reads an absolute symlink target as a path inside root.
type rootFS struct{ root string }

// lstat is Lstat for a path where no parent is a symlink.
func (r rootFS) lstat(p string) (fs.FileInfo, error) { return os.Lstat(r.root + p) }

// place maps a virtual path to a real path. It resolves the symlinks in the
// parent directories inside root (the operating system would follow absolute
// targets out of root).
func (r rootFS) place(p string) (string, error) {
	dir, base := path.Split(p)
	parent, err := r.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	return r.root + path.Join(parent, base), nil
}

// Lstat keeps the suffix "/." so that the system checks the search permission.
func (r rootFS) Lstat(p string) (fs.FileInfo, error) {
	if dir, ok := strings.CutSuffix(p, "/."); ok {
		q, err := r.place(dir + "/")
		if err != nil {
			return nil, err
		}
		return os.Lstat(strings.TrimSuffix(q, "/") + "/.")
	}
	q, err := r.place(p)
	if err != nil {
		return nil, err
	}
	return os.Lstat(q)
}

func (r rootFS) Readlink(p string) (string, error) {
	q, err := r.place(p)
	if err != nil {
		return "", err
	}
	return os.Readlink(q)
}

func (r rootFS) Glob(pattern string) ([]string, error) {
	dir, base := path.Split(pattern)
	parent, err := r.EvalSymlinks(dir)
	if err != nil {
		return nil, nil // a missing directory has no match
	}
	m, err := filepath.Glob(r.root + path.Join(parent, base))
	for i := range m {
		m[i] = path.Join(dir, path.Base(m[i]))
	}
	return m, err
}

func (r rootFS) EvalSymlinks(p string) (string, error) {
	resolved := "/"
	rest := strings.Split(p, "/")
	hops := 0
	for len(rest) > 0 {
		c := rest[0]
		rest = rest[1:]
		switch c {
		case "", ".":
			continue
		case "..":
			resolved = path.Dir(resolved)
			continue
		}
		next := path.Join(resolved, c)
		fi, err := r.lstat(next)
		if err != nil {
			return "", err
		}
		if fi.Mode()&fs.ModeSymlink == 0 {
			resolved = next
			continue
		}
		if hops++; hops > 40 {
			return "", errors.New("too many levels of symbolic links")
		}
		t, err := os.Readlink(r.root + next)
		if err != nil {
			return "", err
		}
		if path.IsAbs(t) {
			resolved = "/"
		}
		rest = append(strings.Split(t, "/"), rest...)
	}
	return resolved, nil
}
