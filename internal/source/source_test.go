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
		{"https://h/x?f=y.yaml.tmpl", "https://h/x" + tmpl},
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

func TestDisplay(t *testing.T) {
	tests := []struct{ src, want string }{
		{"https://h/x.yaml.tmpl", "https://h/x.yaml.tmpl"},
		{"https://user:pw@h:8443/x.yaml.tmpl", "https://h:8443/x.yaml.tmpl"},
		{"https://h/x.yaml.tmpl?token=X", "https://h/x.yaml.tmpl"},
		{"https://h/x.yaml.tmpl#frag", "https://h/x.yaml.tmpl"},
		{"https://h/x.yaml.tmpl?#frag", "https://h/x.yaml.tmpl"},
		{"https://u:p@h/x?a=b#c", "https://h/x"},
		{"https://h:bad/x?token=X", "<invalid URL>"},
		{"https://h/%zz?token=X", "<invalid URL>"},
		{"user:PASS@h/x?next=https://a", "<invalid URL>"},
		{"./a?b.yaml.tmpl", "./a?b.yaml.tmpl"},
		{"/a/x.yaml.tmpl", "/a/x.yaml.tmpl"},
	}
	for _, tt := range tests {
		if got := Display(tt.src); got != tt.want {
			t.Errorf("Display(%q) = %q, want %q", tt.src, got, tt.want)
		}
	}
}

func TestCheckErrorsOmitSecrets(t *testing.T) {
	for _, src := range []string{"http://u:PASSWORD@h/x.yaml.tmpl?token=SECRET#FRAG", "https://u:PASSWORD@h/x?token=SECRET#FRAG", "user:PASSWORD@h/x.yaml.tmpl?next=https://a"} {
		err := Check(src)
		if err == nil {
			t.Fatalf("Check(%q) accepted", src)
		}
		for _, secret := range []string{"PASSWORD", "SECRET", "FRAG"} {
			if strings.Contains(err.Error(), secret) {
				t.Errorf("Check(%q) = %q", src, err)
			}
		}
	}
}
