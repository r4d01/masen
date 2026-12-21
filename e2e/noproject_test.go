//go:build e2e

package e2e

import (
	"os"
	"strings"
	"testing"
)

func TestNoProject(t *testing.T) {
	for _, args := range [][]string{{"true"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			e := newEnv(t)
			if err := os.RemoveAll(e.ConfigDir); err != nil {
				t.Fatal(err)
			}
			r := run(t, e, args...)
			if r.Code != 0 {
				t.Fatalf("exit code %d\nstderr: %s", r.Code, r.Stderr)
			}
			for _, want := range []string{"none for this directory", "masen --import <file or URL> creates " + e.ConfigDir} {
				if !strings.Contains(r.Stderr, want) {
					t.Errorf("stderr lacks %q:\n%s", want, r.Stderr)
				}
			}
			if _, err := os.Stat(e.ConfigDir); !os.IsNotExist(err) {
				t.Errorf("config directory exists afterwards: %v", err)
			}
		})
	}
}
