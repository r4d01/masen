package bwrap

import (
	"os"
	"strings"
	"testing"
)

func TestShell(t *testing.T) {
	argv := []string{"--clearenv", "--setenv", "A", "it's here", "--ro-bind-data", "4", "/etc/ssh/ssh_config",
		"--setenv", "V", "--bind-data", "--tmpfs", "/tmp", "--chdir", "/my dir",
		"/run/masen/masen", "__init", "--", "echo", "", "$HOME", "--bind-data", "9"}
	got := Shell(argv)
	want := `bwrap --clearenv --setenv A 'it'\''s here' --ro-bind-data <fd 4> /etc/ssh/ssh_config ` +
		`--setenv V --bind-data --tmpfs /tmp --chdir '/my dir' ` +
		`/run/masen/masen __init -- echo '' '$HOME' --bind-data 9`
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestParseBwrapVersion(t *testing.T) {
	for in, want := range map[string]version{
		"bubblewrap 0.11.0\n":   {0, 11, 0},
		"bubblewrap 0.8.0":      {0, 8, 0},
		"bubblewrap 0.10.0-rc1": {0, 10, 0},
		"bubblewrap 1.2":        {1, 2, 0},
	} {
		v, err := parseBwrapVersion(in)
		if err != nil || v != want {
			t.Errorf("%q: %v %v", in, v, err)
		}
	}
	for _, in := range []string{"", "bwrap 0.11.0", "bubblewrap", "bubblewrap x.y"} {
		if _, err := parseBwrapVersion(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestParseKernel(t *testing.T) {
	for in, want := range map[string]version{
		"6.18.50+rpt-rpi-v8": {6, 18, 50}, "5.11.0": {5, 11, 0}, "5.4": {5, 4, 0},
	} {
		v, err := parseKernel(in)
		if err != nil || v != want {
			t.Errorf("%q: %v %v", in, v, err)
		}
	}
	if _, err := parseKernel("weird"); err == nil {
		t.Error("accepted")
	}
}

func TestVerify(t *testing.T) {
	cases := []struct {
		name, out, kernel string
		mode              os.FileMode
		wantErr           string
	}{
		{"ok", "bubblewrap 0.11.0", "5.11.0", 0o755, ""},
		{"newer", "bubblewrap 0.12.1", "6.1.0-13-amd64", 0o755, ""},
		{"old bwrap", "bubblewrap 0.10.9", "6.1.0", 0o755, "0.10.9"},
		{"setuid", "bubblewrap 0.11.0", "6.1.0", 0o755 | os.ModeSetuid, "setuid"},
		{"old kernel", "bubblewrap 0.11.0", "5.10.200", 0o755, "5.10.200"},
		{"bad output", "hello", "6.1.0", 0o755, "cannot read"},
	}
	for _, c := range cases {
		err := verify("/usr/bin/bwrap", c.out, c.mode, c.kernel)
		switch {
		case c.wantErr == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.wantErr != "" && (err == nil || !strings.Contains(err.Error(), c.wantErr)):
			t.Errorf("%s: err = %v, want %q", c.name, err, c.wantErr)
		}
	}
}

func TestCheckVersionSkippedWithoutOverlay(t *testing.T) {
	if err := CheckVersion("/nonexistent/bwrap", false); err != nil {
		t.Fatal(err)
	}
}
