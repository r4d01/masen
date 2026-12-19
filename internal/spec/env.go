package spec

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// safeEnv is passed from the host if set; LC_* is passed as a prefix.
var safeEnv = []string{"TERM", "COLORTERM", "LANG", "LANGUAGE", "TZ", "PATH", "USER", "LOGNAME", "SHELL", "NO_COLOR"}

const proxyURL = "http://127.0.0.1:3128"

// masenEnv returns the variables masen sets, with HOME.
func masenEnv(home string) []EnvVar {
	set := func(n, v string) EnvVar { return EnvVar{Name: n, Value: v, From: EnvMasen} }
	return []EnvVar{
		set("HOME", home),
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

// checkEnvKeys refuses profile env names that are not valid variable names
// or that masen sets itself. Build and Check both use it.
func checkEnvKeys(keys []string, home string) error {
	masen := map[string]bool{}
	for _, v := range masenEnv(home) {
		masen[v.Name] = true
	}
	for _, k := range keys {
		if err := CheckEnvName(k); err != nil {
			return err
		}
		if masen[k] {
			return fmt.Errorf("env name %q is set by masen itself and can't be listed in the profile", k)
		}
	}
	return nil
}

func buildEnv(env, keys []string, home string) (vars []EnvVar, unset []string, err error) {
	if err := checkEnvKeys(keys, home); err != nil {
		return nil, nil, err
	}
	masen := masenEnv(home)
	seen := map[string]bool{}
	for _, v := range masen {
		seen[v.Name] = true
	}
	// Safe variables, in host order of first appearance, de-duplicated.
	vars = append(vars, masen...)
	done := map[string]bool{}
	for _, kv := range env {
		k, _, found := strings.Cut(kv, "=")
		if !found || done[k] || seen[k] || !isSafe(k) {
			continue
		}
		done[k] = true
		val, _ := lookupEnv(env, k)
		vars = append(vars, EnvVar{Name: k, Value: val, From: EnvSafe})
	}
	for _, k := range keys {
		if done[k] || seen[k] {
			continue
		}
		seen[k] = true
		if val, ok := lookupEnv(env, k); ok {
			vars = append(vars, EnvVar{Name: k, Value: val, From: EnvProfile})
		} else {
			unset = append(unset, k)
		}
	}
	sort.SliceStable(vars, func(i, j int) bool { return vars[i].Name < vars[j].Name })
	return vars, unset, nil
}
