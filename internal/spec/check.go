package spec

import (
	"fmt"
	"path"
)

// Check runs the profile checks that need neither the current folder nor the
// host's files, so that "masen --edit" can run them on save. home must be an
// absolute path.
//
// It checks that every mount mode parses; that "~user" is not used; that
// absolute and "~" paths, once expanded and cleaned, are not refused mount
// paths; that no two absolute or "~" entries resolve to the same path (~/x and
// /home/u/x) and no two relative entries clean to the same path (secrets and
// ./secrets/); that every port entry parses and no two use the same host port; that every allow entry parses (a bare IPv6 address is
// refused); and that every env name is valid and not set by masen itself.
//
// A relative entry is never compared with an absolute one and never checked
// against the refused paths, because its place depends on the current folder.
//
// It leaves to Build: missing paths, symlinks, sockets, the device rules (dev
// only on a device node, and only dev on one), the overlay type rule, the
// profile-folder overlap, the current folder and the executables. Errors use Build's wording.
func Check(mounts []MountEntry, ports, allow, envKeys []string, home string) error {
	if !path.IsAbs(home) {
		return fmt.Errorf("the home folder %q is not an absolute path", home)
	}
	home = path.Clean(home)
	abs := map[string]string{}
	rel := map[string]string{}
	for _, e := range mounts {
		if _, err := ParseMode(string(e.Mode)); err != nil {
			return fmt.Errorf("mount %q: %v", e.Path, err)
		}
		seen, key := abs, ""
		if e.Path != "" && e.Path[0] != '~' && !path.IsAbs(e.Path) {
			seen, key = rel, path.Clean(e.Path)
		} else {
			dest, err := expand(e.Path, home, "/")
			if err != nil {
				return fmt.Errorf("mount %s", err)
			}
			if why := refusedReason(dest); why != "" {
				return fmt.Errorf("mount %q is refused (%s): %s", e.Path, dest, why)
			}
			key = dest
		}
		if prev, dup := seen[key]; dup {
			return fmt.Errorf("mount %q (%s) and %q (%s) both resolve to %s",
				prev, OriginProfile, e.Path, OriginProfile, key)
		}
		seen[key] = e.Path
	}
	if _, err := parsePorts(ports, nil); err != nil {
		return err
	}
	if _, err := parseAllowList(allow); err != nil {
		return err
	}
	return checkEnvKeys(envKeys, home)
}
