package hostrun

import (
	"errors"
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
		{"/dev/ttyACM0:dev", "/dev/ttyACM0", spec.ModeDev},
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
	o, err := parseFlags([]string{"--mount", "a:rw", "--mount=b", "--dry-run", "true", "--dry-run", "-x"})
	if err != nil {
		t.Fatal(err)
	}
	if !o.dryRun || len(o.mounts) != 2 {
		t.Errorf("options = %+v", o)
	}
	if got := strings.Join(o.program, " "); got != "true --dry-run -x" {
		t.Errorf("program = %q", got)
	}
}

func TestParseFlagsErrors(t *testing.T) {
	for _, args := range [][]string{{}, {"--bogus", "x"}, {"--dry-run"}, {"--mount", "", "x"}, {"--profile", "p", "true"}, {"--profile=p", "--edit"}, {"--edit", "--profile", "p"}} {
		if _, err := parseFlags(args); err == nil {
			t.Errorf("parseFlags(%q) succeeded", args)
		}
	}
}

func TestParseFlagsAlone(t *testing.T) {
	for _, name := range []string{"init", "create", "edit"} {
		for _, arg := range []string{"--" + name, "-" + name} {
			o, err := parseFlags([]string{arg})
			if err != nil || len(o.program) != 0 || o.init != (name == "init") || o.create != (name == "create") || o.edit != (name == "edit") {
				t.Errorf("parseFlags(%q) = %+v, %v", arg, o, err)
			}
		}
	}
}

func TestParseFlagsExclusive(t *testing.T) {
	for _, tt := range []struct {
		args []string
		name string
	}{
		{[]string{"--init", "--mount", "x"}, "init"},
		{[]string{"--mount", "x", "--init"}, "init"},
		{[]string{"--create", "--dry-run"}, "create"},
		{[]string{"--dry-run=false", "--edit"}, "edit"},
		{[]string{"--edit", "ls"}, "edit"},
		{[]string{"--init", "ls"}, "init"},
		{[]string{"--create", "--init"}, "create"},
		{[]string{"--init", "--create"}, "init"},
		{[]string{"--edit", "--init", "--create"}, "edit"},
		{[]string{"--create", "--edit", "--init"}, "create"},
		{[]string{"--mount", "--edit", "--init"}, "init"},
		{[]string{"--dry-run", "--create", "--edit"}, "create"},
	} {
		_, err := parseFlags(tt.args)
		if err == nil || err.Error() != "--"+tt.name+" takes no other option" {
			t.Errorf("parseFlags(%q) error = %v", tt.args, err)
		}
	}
}

func TestParseFlagsAfterProgram(t *testing.T) {
	for _, name := range []string{"init", "create", "edit"} {
		o, err := parseFlags([]string{"ls", "--" + name})
		if err != nil || o.init || o.create || o.edit || strings.Join(o.program, " ") != "ls --"+name {
			t.Errorf("got %+v, %v", o, err)
		}
	}
}

func TestParseFlagsHelp(t *testing.T) {
	for _, args := range [][]string{{"--edit", "-h"}, {"-h", "--edit"}, {"--init", "--mount", "x", "-h"}, {"--create", "--help", "ls"}, {"-h", "--init", "--create"}} {
		if _, err := parseFlags(args); !errors.Is(err, errHelp) {
			t.Errorf("parseFlags(%q) error = %v, want help", args, err)
		}
	}
}
