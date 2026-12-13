package hostrun

import (
	"strings"
	"testing"

	"github.com/r4d01/masen/internal/profile"
)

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

func TestCloneAnswer(t *testing.T) {
	for line, want := range map[string][2]bool{
		"y": {true, true}, "Y": {true, true}, "yes": {true, true}, " YES ": {true, true},
		"n": {false, true}, "N": {false, true}, "no": {false, true}, "No": {false, true},
		"": {false, false}, "x": {false, false}, "ye": {false, false}, "yess": {false, false}, "nope": {false, false},
	} {
		c, ok := cloneAnswer(line)
		if c != want[0] || ok != want[1] {
			t.Errorf("cloneAnswer(%q) = %v, %v", line, c, ok)
		}
	}
}

func TestCloneRows(t *testing.T) {
	mk := func(id, file string) profile.Candidate {
		return profile.Candidate{File: file, Profile: profile.Profile{ID: id}}
	}
	in := []profile.Candidate{mk("b", "project-2.yaml"), mk("a\x1b[31m", "project-9.yaml"), mk("b", "project-1.yaml")}
	sorted, rows := cloneRows(in)
	want := []string{"", "b (project-1.yaml)", "b (project-2.yaml)"}
	if len(rows) != 3 {
		t.Fatalf("rows = %q", rows)
	}
	if strings.ContainsRune(rows[0], 0x1b) || rows[1] != want[1] || rows[2] != want[2] {
		t.Errorf("rows = %q", rows)
	}
	if sorted[0].File != "project-9.yaml" || sorted[1].File != "project-1.yaml" || in[0].File != "project-2.yaml" {
		t.Errorf("sorted = %v, input changed = %v", sorted, in)
	}
}
