//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExitCodes(t *testing.T) {
	cases := []struct {
		name string
		argv []string
		code int
	}{
		{"true", []string{"true"}, 0},
		{"false", []string{"false"}, 1},
		{"missing program", []string{"masen-no-such-program"}, 127},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			before := listing(t, e.WorkDir)
			r := run(t, e, c.argv...)
			if r.Code != c.code {
				t.Errorf("exit code %d, want %d\nstderr: %s", r.Code, c.code, r.Stderr)
			}
			if c.code != 127 && strings.Contains(r.Stderr, "masen:") {
				t.Errorf("unexpected masen error line:\n%s", r.Stderr)
			}
			sameListing(t, e.WorkDir, before)
		})
	}
}

// A bwrap wrapper adds an invalid option. This causes bubblewrap to fail
// before the program starts. The wrapper is outside the working directory and each mount.
func TestSetupFailureExits125(t *testing.T) {
	e := newEnv(t)
	bin := t.TempDir()
	script := "#!/bin/sh\nexec " + bwrapBin + " --masen-forced-invalid-option \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "bwrap"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	before := listing(t, e.WorkDir)
	r := runOptsIn(t, e, runOpts{PathPrefix: bin}, "true")
	if r.Code != 125 {
		t.Errorf("exit code %d, want 125\nstderr: %s", r.Code, r.Stderr)
	}
	if !strings.Contains(r.Stderr, "masen-forced-invalid-option") {
		t.Errorf("bubblewrap's error output is missing:\n%s", r.Stderr)
	}
	if !strings.Contains(r.Stderr, "the sandbox setup failed") {
		t.Errorf("no setup failure message:\n%s", r.Stderr)
	}
	sameListing(t, e.WorkDir, before)
}

// __init exits with code 125 when it cannot take the terminal as its controlling
// terminal. A terminal session must not cause this.
func TestTrueUnderPTY(t *testing.T) {
	e := newEnv(t)
	before := listing(t, e.WorkDir)
	var r result
	out := withPTY(t, func(slave *os.File) {
		r = runOptsIn(t, e, runOpts{Stdin: slave, Stdout: slave, Stderr: slave}, "true")
	})
	if r.Code != 0 {
		t.Errorf("exit code %d, want 0\nterminal output: %q", r.Code, out)
	}
	sameListing(t, e.WorkDir, before)
}
