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

// Source is the grants of one origin: the top level, or one profile.
type Source struct {
	Origin Origin
	Mounts []MountEntry
	Ports  []string
	Allow  []string
	Env    []string
}

// Prepare prepares the top level only. It is PrepareSources with one source.
func Prepare(mounts []MountEntry, ports, allow, envKeys []string, home, cwd string) (Prepared, error) {
	top := Source{Origin: OriginProject, Mounts: mounts, Ports: ports, Allow: allow, Env: envKeys}
	return PrepareSources([]Source{top}, home, cwd)
}

// PrepareSources checks the grants of the sources, merges them in the order
// given, and keeps the parsed result. It needs neither the files of the host
// nor the --mount and --port entries, so "masen --edit" can run it on save.
// home and cwd must be absolute paths.
//
// Identical entries merge, and the first source keeps the entry. Two mounts
// with the same destination and different modes are an error. So are two ports
// with the same host port and different values. The error names both sources.
//
// The checks run in this order: allow entries (it refuses a bare IPv6 address),
// env names, ports, the env names that masen sets itself, then the mounts
// (modes and paths).
//
// Build does the checks that need host files: missing paths, symlinks,
// sockets, the device rules and the overlay type rule. Hostrun does the
// config-directory overlap check and the executable checks.
func PrepareSources(sources []Source, home, cwd string) (Prepared, error) {
	if !path.IsAbs(home) {
		return Prepared{}, fmt.Errorf("the home directory %q is not an absolute path", home)
	}
	if !path.IsAbs(cwd) {
		return Prepared{}, fmt.Errorf("the working directory %q is not an absolute path", cwd)
	}
	home, cwd = path.Clean(home), path.Clean(cwd)
	var allowEntries, envKeys []string
	for _, src := range sources {
		allowEntries = append(allowEntries, src.Allow...)
		envKeys = append(envKeys, src.Env...)
	}
	allowEntries, envKeys = unique(allowEntries), unique(envKeys)
	allowList, err := parseAllowList(allowEntries)
	if err != nil {
		return Prepared{}, err
	}
	for _, k := range envKeys {
		if err := CheckEnvName(k); err != nil {
			return Prepared{}, err
		}
	}
	var ports []Port
	for _, src := range sources {
		if ports, err = appendPorts(ports, src.Ports, src.Origin); err != nil {
			return Prepared{}, err
		}
	}
	if err := checkReservedEnv(envKeys, home); err != nil {
		return Prepared{}, err
	}
	var mounts []ResolvedMount
	for _, src := range sources {
		if mounts, err = resolveMounts(mounts, src.Mounts, src.Origin, home, cwd); err != nil {
			return Prepared{}, err
		}
	}
	return Prepared{Home: home, Cwd: cwd, Allow: allowList, Ports: ports, Mounts: mounts, EnvKeys: envKeys}, nil
}

// unique returns the entries without the repeats, in the order of their first
// appearance.
func unique(entries []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, e := range entries {
		if !seen[e] {
			seen[e] = true
			out = append(out, e)
		}
	}
	return out
}
