//go:build e2e

package e2e

import (
	"os"
	"strings"
	"testing"
)

func TestNoProfile(t *testing.T) {
	for _, args := range [][]string{{"--dry-run", "true"}, {"true"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			e := newEnv(t)
			if err := os.RemoveAll(e.Profile); err != nil {
				t.Fatal(err)
			}
			r := run(t, e, args...)
			if r.Code != 0 {
				t.Fatalf("exit code %d\nstderr: %s", r.Code, r.Stderr)
			}
			for _, want := range []string{"none for this folder", "masen --init"} {
				if !strings.Contains(r.Stderr, want) {
					t.Errorf("stderr lacks %q:\n%s", want, r.Stderr)
				}
			}
			if _, err := os.Stat(e.Profile); !os.IsNotExist(err) {
				t.Errorf("profile folder exists afterwards: %v", err)
			}
		})
	}
}

func TestProfileIDInSummary(t *testing.T) {
	e := newEnv(t)
	e.writeProfile(t, "")
	r := run(t, e, "--dry-run", "true")
	if r.Code != 0 {
		t.Fatalf("exit code %d\nstderr: %s", r.Code, r.Stderr)
	}
	if want := "(profileId " + e.Project + ")"; !strings.Contains(r.Stderr, want) {
		t.Errorf("stderr lacks %q:\n%s", want, r.Stderr)
	}
}
