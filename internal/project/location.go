package project

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
)

// Dir returns the config directory $HOME/.config/masen. The home path must be
// absolute.
func Dir(home string) (string, error) {
	if !filepath.IsAbs(home) {
		return "", fmt.Errorf("$HOME must be an absolute path, got %q: set HOME to your home directory", home)
	}
	return filepath.Join(filepath.Clean(home), ".config", "masen"), nil
}

// FileName returns the name of the project file of a directory: "project-<first 32 hex
// characters of SHA-256 of physicalCwd>.yaml".
func FileName(physicalCwd string) string {
	sum := sha256.Sum256([]byte(physicalCwd))
	return "project-" + hex.EncodeToString(sum[:])[:32] + ".yaml"
}

// Path returns the path of the project file of physicalCwd.
func Path(home, physicalCwd string) (string, error) {
	dir, err := Dir(home)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, FileName(physicalCwd)), nil
}

// ResolvePath returns the physical path of p. A relative p starts at start.
// The path is not cleaned before it is resolved, so each link is resolved
// before the ".." that follows it, as the operating system does.
func ResolvePath(start, p string) (string, error) {
	if !filepath.IsAbs(p) {
		p = start + "/" + p
	}
	return filepath.EvalSymlinks(p)
}

// PhysicalCwd returns the working directory with the symlinks resolved.
func PhysicalCwd() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(wd)
}
