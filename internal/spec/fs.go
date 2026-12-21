package spec

import (
	"io/fs"
	"os"
	"path/filepath"
)

// fsys is the host access that spec needs. Tests use a rooted version on
// temporary directories.
type fsys interface {
	Lstat(p string) (fs.FileInfo, error)
	Readlink(p string) (string, error)
	EvalSymlinks(p string) (string, error)
	Glob(pattern string) ([]string, error)
}

// hostFS is the real file system.
type hostFS struct{}

func (hostFS) Lstat(p string) (fs.FileInfo, error)   { return os.Lstat(p) }
func (hostFS) Readlink(p string) (string, error)     { return os.Readlink(p) }
func (hostFS) EvalSymlinks(p string) (string, error) { return filepath.EvalSymlinks(p) }
func (hostFS) Glob(pattern string) ([]string, error) { return filepath.Glob(pattern) }
