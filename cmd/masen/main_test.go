package main

import "testing"

func TestDispatch(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no args", []string{"masen"}, "host"},
		{"init", []string{"masen", "__init", "x"}, "init"},
		{"connect", []string{"masen", "__connect", "h", "22"}, "connect"},
		{"other", []string{"masen", "run", "__init"}, "host"},
		{"flag", []string{"masen", "-h"}, "host"},
		{"empty arg", []string{"masen", ""}, "host"},
		{"nil args", nil, "host"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			mk := func(name string, code int) func([]string) int {
				return func([]string) int { got = name; return code }
			}
			r := roles{init: mk("init", 1), connect: mk("connect", 2), host: mk("host", 3)}
			code := dispatch(tt.args, r)
			if got != tt.want {
				t.Errorf("role = %q, want %q", got, tt.want)
			}
			want := map[string]int{"init": 1, "connect": 2, "host": 3}[tt.want]
			if code != want {
				t.Errorf("code = %d, want %d", code, want)
			}
		})
	}
}

func TestRunWithoutRequiredArgumentsReturns125(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())
	for _, a := range [][]string{{"masen"}, {"masen", "__init"}, {"masen", "__connect"}} {
		if c := run(a); c != 125 {
			t.Errorf("run(%v) = %d, want 125", a, c)
		}
	}
}
