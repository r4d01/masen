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

// lookupEnv returns the value of the last assignment of name in env.
func lookupEnv(env []string, name string) (string, bool) {
	v, ok := "", false
	for _, kv := range env {
		if k, val, found := strings.Cut(kv, "="); found && k == name {
			v, ok = val, true
		}
	}
	return v, ok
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

func buildEnv(env []string, keys []EnvName, home, cwd string) (vars []EnvVar, unset []EnvName) {
	masen := masenEnv(home, cwd)
	seen := map[string]bool{}
	for _, v := range masen {
		seen[v.Name] = true
	}
	// Safe variables, in the order of their first appearance on the host, without duplicates.
	vars = append(vars, masen...)
	done := map[string]bool{}
	for _, kv := range env {
		k, _, found := strings.Cut(kv, "=")
		if !found || done[k] || seen[k] || !isSafe(k) {
			continue
		}
		done[k] = true
		val, _ := lookupEnv(env, k)
		vars = append(vars, EnvVar{Name: k, Value: val})
	}
	for _, k := range keys {
		if done[k.Name] || seen[k.Name] {
			continue
		}
		seen[k.Name] = true
		if val, ok := lookupEnv(env, k.Name); ok {
			vars = append(vars, EnvVar{Name: k.Name, Value: val})
		} else {
			unset = append(unset, k)
		}
	}
	listed := map[string]Origin{}
	for _, k := range keys {
		listed[k.Name] = k.Origin
	}
	for i := range vars {
		if o, ok := listed[vars[i].Name]; ok {
			vars[i].Origin = o
		}
	}
	sort.SliceStable(vars, func(i, j int) bool { return vars[i].Name < vars[j].Name })
	return vars, unset
}
