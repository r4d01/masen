package hostrun

import "testing"

func TestYes(t *testing.T) {
	for line, want := range map[string]bool{
		"y": true, "Y": true, "yes": true, "YES": true, " yes ": true,
		"n": false, "": false, "ye": false, "yess": false, "x": false,
	} {
		if got := yes(line); got != want {
			t.Errorf("yes(%q) = %v", line, got)
		}
	}
}
