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
	} {
		if got := Main(args); got != 125 {
			t.Errorf("Main(%q) = %d, want 125", args, got)
		}
	}
}

func TestParseArgs(t *testing.T) {
	for _, tc := range []struct {
		args []string
		prog []string
		ok   bool
	}{
		{[]string{"masen", "__init", "--", "x"}, []string{"x"}, true},
		{[]string{"masen", "__init", "--", "x", "y"}, []string{"x", "y"}, true},
		{[]string{"masen", "__init", "--"}, nil, false},
		{[]string{"masen", "__init", "x"}, nil, false},
	} {
		prog, ok := parseArgs(tc.args)
		if ok != tc.ok || (ok && (len(prog) != len(tc.prog) || prog[0] != tc.prog[0])) {
			t.Errorf("parseArgs(%q) = %q %v", tc.args, prog, ok)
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
