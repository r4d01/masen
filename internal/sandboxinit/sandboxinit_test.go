package sandboxinit

import (
	"os/exec"
	"testing"
)

func TestUsage(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{"masen", "__init"},
		{"masen", "__init", "--"},
		{"masen", "__init", "x", "y"},
		{"masen", "run", "--", "x"},
		{"masen", "__init", "--ide-port", "x", "--", "true"},
		{"masen", "__init", "--ide-port", "--", "true"},
	} {
		if got := Main(args); got != 125 {
			t.Errorf("Main(%q) = %d, want 125", args, got)
		}
	}
}

func TestParseArgs(t *testing.T) {
	for _, tc := range []struct {
		args []string
		port int
		prog []string
		ok   bool
	}{
		{[]string{"masen", "__init", "--", "x"}, 0, []string{"x"}, true},
		{[]string{"masen", "__init", "--ide-port", "12345", "--", "x", "y"}, 12345, []string{"x", "y"}, true},
		{[]string{"masen", "__init", "--ide-port", "65535", "--", "x"}, 65535, []string{"x"}, true},
		{[]string{"masen", "__init", "--ide-port"}, 0, nil, false},
		{[]string{"masen", "__init", "--ide-port", "--", "x"}, 0, nil, false},
		{[]string{"masen", "__init", "--ide-port", "12345"}, 0, nil, false},
		{[]string{"masen", "__init", "--ide-port", "12345", "--"}, 0, nil, false},
		{[]string{"masen", "__init", "--ide-port", "0", "--", "x"}, 0, nil, false},
		{[]string{"masen", "__init", "--ide-port", "65536", "--", "x"}, 0, nil, false},
		{[]string{"masen", "__init", "--ide-port", "-1", "--", "x"}, 0, nil, false},
		{[]string{"masen", "__init", "--ide-port", "012345", "--", "x"}, 0, nil, false},
		{[]string{"masen", "__init", "--ide-port", "abc", "--", "x"}, 0, nil, false},
		{[]string{"masen", "__init", "--ide-port", "1", "--ide-port", "2", "--", "x"}, 0, nil, false},
	} {
		port, prog, ok := parseArgs(tc.args)
		if ok != tc.ok || (ok && (port != tc.port || len(prog) != len(tc.prog) || prog[0] != tc.prog[0])) {
			t.Errorf("parseArgs(%q) = %d %q %v", tc.args, port, prog, ok)
		}
	}
}

func TestStatusCode(t *testing.T) {
	for _, tc := range []struct {
		name   string
		script string
		want   int
	}{
		{"normal exit", "exit 0", 0},
		{"non-zero exit", "exit 7", 7},
		{"signal", "kill -9 $$", 137},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command("sh", "-c", tc.script)
			_ = cmd.Run() // the exit status is what the test inspects
			if got := statusCode(cmd.ProcessState); got != tc.want {
				t.Errorf("statusCode = %d, want %d", got, tc.want)
			}
		})
	}
}
