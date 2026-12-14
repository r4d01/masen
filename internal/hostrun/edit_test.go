package hostrun

import (
	"reflect"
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
