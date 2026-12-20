package spec

import (
	"fmt"
	"path"
)

// Check runs the profile checks that need neither the current folder nor the
// host's files, so that "masen --edit" can run them on save. home must be an
// absolute path.
//
// It checks that every port entry parses and no two use the same host port;
// that every allow entry parses (a bare IPv6 address is refused); and that
// every env name is valid and not set by masen itself. Mount modes and paths
// are checked by ResolveMounts, which needs the current folder.
//
// It leaves to Build: missing paths, symlinks, sockets, the device rules (dev
// only on a device node, and only dev on one) and the overlay type rule. The
// profile-folder overlap and the executable checks run in hostrun, not in
// Build. Errors use Build's wording.
func Check(ports, allow, envKeys []string, home string) error {
	if !path.IsAbs(home) {
		return fmt.Errorf("the home folder %q is not an absolute path", home)
	}
	home = path.Clean(home)
	if _, err := parsePorts(ports, nil); err != nil {
		return err
	}
	if _, err := parseAllowList(allow); err != nil {
		return err
	}
	return checkEnvKeys(envKeys, home)
}
