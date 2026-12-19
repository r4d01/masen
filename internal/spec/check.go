package spec

import (
	"fmt"
	"path"
)

// Check runs the profile checks that need neither the current folder nor the
// host's files, so that "masen --edit" can run them on save. home must be an
// absolute path.
//
// It checks that every mount mode parses; that every port entry parses and no
// two use the same host port; that every allow entry parses (a bare IPv6
// address is refused); and that every env name is valid and not set by masen
// itself. Mount paths are checked by ResolveMounts, which needs the current
// folder.
//
// It leaves to Build: missing paths, symlinks, sockets, the device rules (dev
// only on a device node, and only dev on one), the overlay type rule, the
// profile-folder overlap, the current folder and the executables. Errors use Build's wording.
func Check(mounts []MountEntry, ports, allow, envKeys []string, home string) error {
	if !path.IsAbs(home) {
		return fmt.Errorf("the home folder %q is not an absolute path", home)
	}
	home = path.Clean(home)
	for _, e := range mounts {
		if _, err := ParseMode(string(e.Mode)); err != nil {
			return fmt.Errorf("mount %q: %v", e.Path, err)
		}
	}
	if _, err := parsePorts(ports, nil); err != nil {
		return err
	}
	if _, err := parseAllowList(allow); err != nil {
		return err
	}
	return checkEnvKeys(envKeys, home)
}
