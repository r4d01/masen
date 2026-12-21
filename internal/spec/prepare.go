package spec

import (
	"fmt"
	"path"
)

// Prepared holds the project file values after all checks that need no host file.
// Prepare makes it and Build takes it, so each value is parsed one time.
type Prepared struct {
	Home    string // clean, absolute
	Cwd     string // clean, absolute, physical working directory
	Allow   AllowList
	Ports   []Port
	Mounts  []ResolvedMount
	EnvKeys []string
}

// Prepare checks the project file values and keeps the parsed result. It needs
// neither the files of the host nor the --mount and --port entries, so "masen
// --edit" can run it on save. home and cwd must be absolute paths.
//
// The checks run in this order: allow entries (it refuses a bare IPv6 address),
// env names, ports (no two with the same host port), the env names that masen
// sets itself, then the mounts (modes, paths, and two entries with the same
// destination).
//
// Build does the checks that need host files: missing paths, symlinks,
// sockets, the device rules and the overlay type rule. Hostrun does the
// config-directory overlap check and the executable checks.
func Prepare(mounts []MountEntry, ports, allow, envKeys []string, home, cwd string) (Prepared, error) {
	if !path.IsAbs(home) {
		return Prepared{}, fmt.Errorf("the home directory %q is not an absolute path", home)
	}
	if !path.IsAbs(cwd) {
		return Prepared{}, fmt.Errorf("the working directory %q is not an absolute path", cwd)
	}
	home, cwd = path.Clean(home), path.Clean(cwd)
	allowList, err := parseAllowList(allow)
	if err != nil {
		return Prepared{}, err
	}
	for _, k := range envKeys {
		if err := CheckEnvName(k); err != nil {
			return Prepared{}, err
		}
	}
	parsedPorts, err := appendPorts(nil, ports, OriginProject)
	if err != nil {
		return Prepared{}, err
	}
	if err := checkReservedEnv(envKeys, home); err != nil {
		return Prepared{}, err
	}
	resolved, err := resolveMounts(nil, mounts, OriginProject, home, cwd)
	if err != nil {
		return Prepared{}, err
	}
	return Prepared{Home: home, Cwd: cwd, Allow: allowList, Ports: parsedPorts, Mounts: resolved, EnvKeys: envKeys}, nil
}
