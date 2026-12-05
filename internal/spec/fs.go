package spec

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// fsys is the host access spec needs. Tests use a rooted version on
// temporary directories.
type fsys interface {
	Lstat(p string) (fs.FileInfo, error)
	Readlink(p string) (string, error)
	EvalSymlinks(p string) (string, error)
	Glob(pattern string) ([]string, error)
}

// rootFS reads the host file system below root. With an empty root it is the
// real file system. Absolute symlink targets are read as inside root.
type rootFS struct{ root string }

// lstat is Lstat for a path whose parents are known to hold no symlinks.
func (r rootFS) lstat(p string) (fs.FileInfo, error) { return os.Lstat(r.root + p) }

// place maps a virtual path to a real one, resolving the symlinks in the
// parent folders inside root (the operating system would follow absolute
// targets out of it).
func (r rootFS) place(p string) (string, error) {
	if r.root == "" {
		return p, nil
	}
	dir, base := path.Split(p)
	parent, err := r.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	return r.root + path.Join(parent, base), nil
}

func (r rootFS) Lstat(p string) (fs.FileInfo, error) {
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
		return nil, nil // a missing folder matches nothing
	}
	m, err := filepath.Glob(r.root + path.Join(parent, base))
	for i := range m {
		m[i] = path.Join(dir, path.Base(m[i]))
	}
	return m, err
}

func (r rootFS) EvalSymlinks(p string) (string, error) {
	if r.root == "" {
		return filepath.EvalSymlinks(p)
	}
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
