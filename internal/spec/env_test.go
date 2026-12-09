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
	vars, unset, err := buildEnv(host, []string{"MY_VAR", "NOT_SET", "NOT_SET", "TERM", "LC_MISSING"}, "/home/u")
	if err != nil {
		t.Fatal(err)
	}
	m := envMap(vars)
	for _, n := range []string{"SECRET", "AWS_TOKEN"} {
		if _, ok := m[n]; ok {
			t.Errorf("%s leaked", n)
		}
	}
	want := map[string]string{
		"TERM": "xterm", "LANG": "C", "LC_ALL": "C", "LC_TIME": "de", "PATH": "/bin", "USER": "u",
		"SHELL": "/bin/sh", "MY_VAR": "1", "HOME": "/home/u", "MASEN": "1",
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
	if m["MY_VAR"].From != EnvProfile || m["TERM"].From != EnvSafe || m["HOME"].From != EnvMasen {
		t.Errorf("wrong sources: %+v", m)
	}
	if !reflect.DeepEqual(unset, []string{"NOT_SET", "LC_MISSING"}) {
		t.Errorf("unset = %v", unset)
	}
	for i := 1; i < len(vars); i++ {
		if vars[i-1].Name > vars[i].Name {
			t.Error("not sorted")
		}
	}
}

func TestBuildEnvErrors(t *testing.T) {
	for _, n := range []string{"HOME", "MASEN", "HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy",
		"NO_PROXY", "no_proxy", "NODE_USE_ENV_PROXY"} {
		_, _, err := buildEnv([]string{"HOME=/h", n + "=x"}, []string{n}, "/h")
		if err == nil || !strings.Contains(err.Error(), "set by masen") {
			t.Errorf("%s: err = %v", n, err)
		}
	}
	for _, n := range []string{"", "1A", "A-B", "A B", "A=B", "ä"} {
		if _, _, err := buildEnv(nil, []string{n}, "/h"); err == nil {
			t.Errorf("name %q accepted", n)
		}
	}
}

func TestEnvLastAssignmentWins(t *testing.T) {
	vars, _, _ := buildEnv([]string{"TERM=a", "TERM=b"}, nil, "/h")
	if envMap(vars)["TERM"].Value != "b" {
		t.Error("expected last value")
	}
}

func TestCheckEnvKeys(t *testing.T) {
	if err := checkEnvKeys([]string{"MY_VAR", "LC_X"}, "/home/u"); err != nil {
		t.Fatal(err)
	}
	err := checkEnvKeys([]string{"A-B"}, "/home/u")
	if err == nil || !strings.Contains(err.Error(), "is not a valid variable name") {
		t.Errorf("invalid name: %v", err)
	}
	err = checkEnvKeys([]string{"HTTP_PROXY"}, "/home/u")
	if err == nil || !strings.Contains(err.Error(), "set by masen itself") {
		t.Errorf("masen name: %v", err)
	}
}
