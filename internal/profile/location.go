package profile

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

var nameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Dir returns the profile folder $HOME/.config/masen. home must be absolute.
func Dir(home string) (string, error) {
	if !filepath.IsAbs(home) {
		return "", fmt.Errorf("$HOME must be an absolute path, got %q: set HOME to your home folder", home)
	}
	return filepath.Join(filepath.Clean(home), ".config", "masen"), nil
}

// Path returns the path of the named profile NAME.yaml.
func Path(home, name string) (string, error) {
	if !nameRE.MatchString(name) {
		return "", fmt.Errorf("invalid profile name %q: use letters, digits, '.', '_' and '-', starting with a letter or digit", name)
	}
	dir, err := Dir(home)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name+".yaml"), nil
}

// DefaultName returns "project-<first 32 hex chars of SHA-256 of physicalCwd>".
// The profile file is DefaultName + ".yaml"; Path adds the extension.
func DefaultName(physicalCwd string) string {
	sum := sha256.Sum256([]byte(physicalCwd))
	return "project-" + hex.EncodeToString(sum[:])[:32]
}

// PhysicalCwd returns the current folder with symlinks resolved.
func PhysicalCwd() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(wd)
}
