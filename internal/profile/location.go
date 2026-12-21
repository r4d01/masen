package profile

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
)

// Dir returns the profile folder $HOME/.config/masen. The home path must be
// absolute.
func Dir(home string) (string, error) {
	if !filepath.IsAbs(home) {
		return "", fmt.Errorf("$HOME must be an absolute path, got %q: set HOME to your home folder", home)
	}
	return filepath.Join(filepath.Clean(home), ".config", "masen"), nil
}

// FileName returns the name of the profile of a folder: "project-<first 32 hex
// characters of SHA-256 of physicalCwd>.yaml".
func FileName(physicalCwd string) string {
	sum := sha256.Sum256([]byte(physicalCwd))
	return "project-" + hex.EncodeToString(sum[:])[:32] + ".yaml"
}

// Path returns the path of the profile of physicalCwd.
func Path(home, physicalCwd string) (string, error) {
	dir, err := Dir(home)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, FileName(physicalCwd)), nil
}

// PhysicalCwd returns the current folder with the symlinks resolved.
func PhysicalCwd() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(wd)
}
