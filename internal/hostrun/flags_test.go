package hostrun

import (
	"strings"
	"testing"

	"github.com/r4d01/masen/internal/spec"
)

func TestParseMount(t *testing.T) {
	tests := []struct {
		in   string
		path string
		mode spec.Mode
	}{
		{"a", "a", spec.ModeRO},
		{"a:rw", "a", spec.ModeRW},
		{"a:hide", "a", spec.ModeHide},
		{"a:overlay", "a", spec.ModeOverlay},
		{"a:ro", "a", spec.ModeRO},
		{"a:b", "a:b", spec.ModeRO},
		{"a:b:rw", "a:b", spec.ModeRW},
		{"a:", "a:", spec.ModeRO},
	}
	for _, tt := range tests {
		got := parseMount(tt.in)
		if got.Path != tt.path || got.Mode != tt.mode {
			t.Errorf("parseMount(%q) = %+v, want %s %s", tt.in, got, tt.path, tt.mode)
		}
	}
}

func TestParseFlags(t *testing.T) {
	o, err := parseFlags([]string{"--profile", "p", "--mount", "a:rw", "--mount=b", "--dry-run", "true", "--dry-run", "-x"})
	if err != nil {
		t.Fatal(err)
	}
	if o.profile != "p" || !o.dryRun || len(o.mounts) != 2 {
		t.Errorf("options = %+v", o)
	}
	if got := strings.Join(o.program, " "); got != "true --dry-run -x" {
		t.Errorf("program = %q", got)
	}
}

func TestParseFlagsErrors(t *testing.T) {
	for _, args := range [][]string{{}, {"--bogus", "x"}, {"--dry-run"}, {"--mount", "", "x"}, {"--profile"}} {
		if _, err := parseFlags(args); err == nil {
			t.Errorf("parseFlags(%q) succeeded", args)
		}
	}
}
