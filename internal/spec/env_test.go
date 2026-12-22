package spec

import (
	"reflect"
	"strings"
	"testing"
)

func envMap(vs []EnvVar) map[string]EnvVar {
	m := map[string]EnvVar{}
	for _, v := range vs {
		m[v.Name] = v
	}
	return m
}

func TestBuildEnv(t *testing.T) {
	host := []string{
		"TERM=xterm", "LANG=C", "LC_ALL=C", "LC_TIME=de", "PATH=/bin", "USER=u", "SHELL=/bin/sh",
		"HOME=/home/u", "SECRET=x", "AWS_TOKEN=y", "HTTP_PROXY=evil", "MY_VAR=1", "MASEN=0",
	}
	vars, unset := buildEnv(host, envNames("MY_VAR", "NOT_SET", "NOT_SET", "TERM", "LC_MISSING"), "/home/u", "/work")
	m := envMap(vars)
	for _, n := range []string{"SECRET", "AWS_TOKEN"} {
		if _, ok := m[n]; ok {
			t.Errorf("%s leaked", n)
		}
	}
	want := map[string]string{
		"TERM": "xterm", "LANG": "C", "LC_ALL": "C", "LC_TIME": "de", "PATH": "/bin", "USER": "u",
		"SHELL": "/bin/sh", "MY_VAR": "1", "HOME": "/home/u", "PWD": "/work", "MASEN": "1",
		"HTTP_PROXY": "http://127.0.0.1:3128", "HTTPS_PROXY": "http://127.0.0.1:3128",
		"http_proxy": "http://127.0.0.1:3128", "https_proxy": "http://127.0.0.1:3128",
		"NO_PROXY": "localhost,127.0.0.1,::1", "no_proxy": "localhost,127.0.0.1,::1",
		"NODE_USE_ENV_PROXY": "1",
	}
	for k, v := range want {
		if m[k].Value != v {
			t.Errorf("%s = %q, want %q", k, m[k].Value, v)
		}
	}
	if len(vars) != len(want) {
		t.Errorf("got %d variables, want %d: %v", len(vars), len(want), vars)
	}
	if !reflect.DeepEqual(unset, envNames("NOT_SET", "LC_MISSING")) {
		t.Errorf("unset = %v", unset)
	}
	for i := 1; i < len(vars); i++ {
		if vars[i-1].Name > vars[i].Name {
			t.Error("not sorted")
		}
	}
}

func TestReservedAndInvalidEnvNames(t *testing.T) {
	for _, n := range []string{"HOME", "PWD", "MASEN", "HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy",
		"NO_PROXY", "no_proxy", "NODE_USE_ENV_PROXY"} {
		err := checkReservedEnv(envNames(n), "/h", "/w")
		if err == nil || !strings.Contains(err.Error(), "set by masen") {
			t.Errorf("%s: err = %v", n, err)
		}
	}
	for _, n := range []string{"", "1A", "A-B", "A B", "A=B", "ä"} {
		if err := CheckEnvName(n); err == nil {
			t.Errorf("name %q accepted", n)
		}
	}
}

func TestEnvLastAssignmentWins(t *testing.T) {
	vars, _ := buildEnv([]string{"TERM=a", "TERM=b"}, nil, "/h", "/w")
	if envMap(vars)["TERM"].Value != "b" {
		t.Error("expected last value")
	}
}

func TestCheckReservedEnv(t *testing.T) {
	if err := checkReservedEnv(envNames("MY_VAR", "LC_X"), "/home/u", "/work"); err != nil {
		t.Fatal(err)
	}
	err := checkReservedEnv(envNames("HTTP_PROXY"), "/home/u", "/work")
	if err == nil || !strings.Contains(err.Error(), "set by masen itself") {
		t.Errorf("masen name: %v", err)
	}
}

// envNames lists names that the top level of the project file gives.
func envNames(names ...string) []EnvName {
	var out []EnvName
	for _, n := range names {
		out = append(out, EnvName{Name: n, Origin: OriginProject})
	}
	return out
}

func TestEnvOriginOfListedNames(t *testing.T) {
	keys := []EnvName{{"MY_VAR", ProfileOrigin("p")}, {"TERM", OriginProject}, {"NOT_SET", ProfileOrigin("p")}}
	vars, unset := buildEnv([]string{"MY_VAR=1", "TERM=x"}, keys, "/h", "/w")
	m := envMap(vars)
	if m["MY_VAR"].Origin != ProfileOrigin("p") || m["TERM"].Origin != OriginProject || m["HOME"].Origin != OriginDefault {
		t.Errorf("origins: %v", vars)
	}
	if len(unset) != 1 || unset[0].Origin != ProfileOrigin("p") {
		t.Errorf("unset: %v", unset)
	}
}
