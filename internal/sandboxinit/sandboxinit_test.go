package sandboxinit

import "testing"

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
