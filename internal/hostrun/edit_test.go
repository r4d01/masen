package hostrun

import (
	"reflect"
	"strings"
	"testing"

	"github.com/r4d01/masen/internal/profile"
	"github.com/r4d01/masen/internal/spec"
)

func TestEditorCommand(t *testing.T) {
	tests := []struct {
		name   string
		vars   map[string]string
		argv   []string
		source string
	}{
		{"visual first", map[string]string{"VISUAL": "a", "EDITOR": "b"}, []string{"a"}, "$VISUAL"},
		{"editor", map[string]string{"EDITOR": "b"}, []string{"b"}, "$EDITOR"},
		{"blank visual", map[string]string{"VISUAL": "  \t", "EDITOR": "b"}, []string{"b"}, "$EDITOR"},
		{"both blank", map[string]string{"VISUAL": " ", "EDITOR": ""}, []string{"vi"}, "default"},
		{"none", nil, []string{"vi"}, "default"},
		{"split", map[string]string{"VISUAL": " code  --wait "}, []string{"code", "--wait"}, "$VISUAL"},
	}
	for _, tt := range tests {
		argv, source := editorCommand(func(k string) string { return tt.vars[k] })
		if !reflect.DeepEqual(argv, tt.argv) || source != tt.source {
			t.Errorf("%s: got %q, %q", tt.name, argv, source)
		}
	}
}

func TestSpecMounts(t *testing.T) {
	got := specMounts([]profile.Mount{{Path: "a", Mode: "rw"}, {Path: "b", Mode: "ro"}})
	want := []spec.MountEntry{{Path: "a", Mode: spec.ModeRW}, {Path: "b", Mode: spec.ModeRO}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
	if specMounts(nil) != nil {
		t.Error("nil mounts not nil")
	}
}

func TestStarterRows(t *testing.T) {
	starters := []profile.Starter{
		{Name: "Alpha", Title: "First tool", Verified: true},
		{Name: "Beta", Title: "Second tool"},
	}
	rows := starterRows(starters)
	if len(rows) != 2 {
		t.Fatalf("rows = %q", rows)
	}
	for i, r := range rows {
		if f := strings.Fields(r); f[0] != starters[i].Name {
			t.Errorf("row %d: first word %q, want %q", i, f[0], starters[i].Name)
		}
	}
	if strings.Contains(rows[0], "unverified") {
		t.Errorf("verified row marked: %q", rows[0])
	}
	if !strings.HasSuffix(rows[1], " (unverified)") || !strings.Contains(rows[1], "Second tool") {
		t.Errorf("row = %q", rows[1])
	}
	// The real list keeps its order.
	real := profile.Starters()
	for i, r := range starterRows(real) {
		if !strings.HasPrefix(r, real[i].Name+" ") {
			t.Errorf("row %d = %q", i, r)
		}
	}
}

func TestStartingLine(t *testing.T) {
	starters := []profile.Starter{{Name: "Alpha", Title: "A b c"}, {Name: "Beta"}}
	pick := func(idx ...int) string {
		names := make([]string, len(idx))
		for i, j := range idx {
			names[i] = starters[j].Name
		}
		return startingLine(names)
	}
	for got, want := range map[string]string{
		pick():     "masen: starting from the empty template",
		pick(0):    "masen: starting from Alpha",
		pick(0, 1): "masen: starting from Alpha, Beta",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
