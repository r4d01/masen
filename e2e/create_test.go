//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/r4d01/masen/internal/profile"
)

func TestCreateThenRun(t *testing.T) {
	e := newEnv(t)
	if err := os.Remove(e.Profile); err != nil && os.RemoveAll(e.Profile) != nil {
		t.Fatal(err)
	}
	r := run(t, e, "--create")
	if r.Code != 0 || r.Stdout != e.profilePath()+"\n" || r.Stderr != "" {
		t.Fatalf("create: %d %q %q", r.Code, r.Stdout, r.Stderr)
	}
	got, err := os.ReadFile(e.profilePath())
	if err != nil || string(got) != string(profile.Template(e.Project)) {
		t.Errorf("profile bytes differ (%v)", err)
	}
	if r := run(t, e, "--dry-run", "true"); r.Code != 0 {
		t.Errorf("dry run: %d %q", r.Code, r.Stderr)
	}
	r = run(t, e, "--create")
	if r.Code != 125 || r.Stdout != "" || !strings.Contains(r.Stderr, "already exists") {
		t.Errorf("second create: %d %q %q", r.Code, r.Stdout, r.Stderr)
	}
}

func TestCreateInSandbox(t *testing.T) {
	e := newEnv(t)
	e.writeProfile(t, "")
	other := filepath.Join(e.Home, "other")
	if err := os.Mkdir(other, 0o755); err != nil {
		t.Fatal(err)
	}
	before := listing(t, e.Profile)
	r := run(t, e, "sh", "-c", `mkdir -p "$HOME/p" && cd "$HOME/p" && /run/masen/masen --create; echo "inner=$?"`)
	if r.Code != 0 || !strings.Contains(r.Stdout, "inner=0") {
		t.Fatalf("%d stdout %q stderr %q", r.Code, r.Stdout, r.Stderr)
	}
	sameListing(t, e.Profile, before)
}
