package source

import (
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	const scheme = "--import takes a local file or an https:// URL, not "
	const tmpl = " is not a project file template: --import takes a .yaml.tmpl file"
	tests := []struct {
		src  string
		want string // empty: accepted
	}{
		{"https://h/x.yaml.tmpl", ""},
		{"HTTPS://h/x.yaml.tmpl", ""},
		{"https://h/x.yaml.tmpl?raw=1", ""},
		{"https://h/x.yaml.tmpl#frag", ""},
		{"./x.yaml.tmpl", ""},
		{"/a/x.yaml.tmpl", ""},
		{"/a:b/x.yaml.tmpl", ""},
		{"http://h/x.yaml.tmpl", scheme + "http://h/x.yaml.tmpl"},
		{"file:///x.yaml.tmpl", scheme + "file:///x.yaml.tmpl"},
		{"ftp://h/x.yaml.tmpl", scheme + "ftp://h/x.yaml.tmpl"},
		{"https:///x.yaml.tmpl", scheme + "https:///x.yaml.tmpl"},
		{"x.yaml", "x.yaml" + tmpl},
		{"x.tmpl", "x.tmpl" + tmpl},
		{"project-abc.yaml", "project-abc.yaml" + tmpl},
		{"https://h/x.yaml", "https://h/x.yaml" + tmpl},
		{"https://h/x?f=y.yaml.tmpl", "https://h/x?f=y.yaml.tmpl" + tmpl},
	}
	for _, tt := range tests {
		err := Check(tt.src)
		if tt.want == "" {
			if err != nil {
				t.Errorf("Check(%q) = %v, want nil", tt.src, err)
			}
			continue
		}
		if err == nil || err.Error() != tt.want {
			t.Errorf("Check(%q) = %v, want %q", tt.src, err, tt.want)
		}
		if err != nil && strings.HasPrefix(err.Error(), "masen: ") {
			t.Errorf("Check(%q) error has a masen: prefix", tt.src)
		}
	}
}
