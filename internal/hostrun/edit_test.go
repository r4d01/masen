package hostrun

import (
	"reflect"
	"testing"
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
