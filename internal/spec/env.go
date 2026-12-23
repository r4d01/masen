package spec

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// masen passes safeEnv from the host if the variable is set. It passes LC_* as
// a prefix.
var safeEnv = []string{"TERM", "COLORTERM", "LANG", "LANGUAGE", "TZ", "PATH", "USER", "LOGNAME", "SHELL", "NO_COLOR"}

const proxyURL = "http://127.0.0.1:3128"

// masenEnv returns the variables that masen sets, with HOME and PWD.
func masenEnv(home, cwd string) []EnvVar {
	set := func(n, v string) EnvVar { return EnvVar{Name: n, Value: v} }
	return []EnvVar{
		set("HOME", home),
		set("PWD", cwd),
		set("MASEN", "1"),
		set("HTTP_PROXY", proxyURL), set("HTTPS_PROXY", proxyURL),
		set("http_proxy", proxyURL), set("https_proxy", proxyURL),
		set("NO_PROXY", "localhost,127.0.0.1,::1"), set("no_proxy", "localhost,127.0.0.1,::1"),
		set("NODE_USE_ENV_PROXY", "1"),
	}
}

func isSafe(name string) bool {
	if strings.HasPrefix(name, "LC_") {
		return true
	}
	for _, s := range safeEnv {
		if s == name {
			return true
		}
	}
	return false
}

// hostEnv returns the host variables by name. An entry without "=" is
// ignored. If a name has several assignments, the last one wins.
func hostEnv(env []string) map[string]string {
	host := make(map[string]string, len(env))
	for _, kv := range env {
		if k, v, found := strings.Cut(kv, "="); found {
			host[k] = v
		}
	}
	return host
}

// CheckEnvName refuses a name that is not a valid variable name.
func CheckEnvName(name string) error {
	if !envName.MatchString(name) {
		return fmt.Errorf("env name %q is not a valid variable name", name)
	}
	return nil
}

// checkReservedEnv refuses project file env names that masen sets itself.
func checkReservedEnv(keys []EnvName, home, cwd string) error {
	masen := map[string]bool{}
	for _, v := range masenEnv(home, cwd) {
		masen[v.Name] = true
	}
	for _, k := range keys {
		if masen[k.Name] {
			return fmt.Errorf("env name %q is set by masen itself and can't be listed in the project file", k.Name)
		}
	}
	return nil
}

// buildEnv returns the variables of the sandbox, sorted by name, and the listed
// names that the host does not set. A name comes from the first source that has
// it: masen, then the listed names with their origins, then the safe host names.
func buildEnv(env []string, keys []EnvName, home, cwd string) (vars []EnvVar, unset []EnvName) {
	host := hostEnv(env)
	vars = masenEnv(home, cwd)
	seen := map[string]bool{}
	for _, v := range vars {
		seen[v.Name] = true
	}
	for _, k := range keys {
		if seen[k.Name] {
			continue
		}
		seen[k.Name] = true
		if val, ok := host[k.Name]; ok {
			vars = append(vars, EnvVar{Name: k.Name, Value: val, Origin: k.Origin})
		} else {
			unset = append(unset, k)
		}
	}
	for name, val := range host {
		if !seen[name] && isSafe(name) {
			vars = append(vars, EnvVar{Name: name, Value: val})
		}
	}
	sort.Slice(vars, func(i, j int) bool { return vars[i].Name < vars[j].Name })
	return vars, unset
}
