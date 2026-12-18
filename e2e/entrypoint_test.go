//go:build e2e

package e2e

import (
	"strings"
	"testing"
)

func TestEntrypoint(t *testing.T) {
	e := newEnv(t)
	e.writeProfile(t, "entrypoints:\n  - name: hello\n    command: [sh, -c, 'echo hi $0', there]\n  - name: other\n    command: ['true']\n")
	r := run(t, e, "--entrypoint", "hello")
	if r.Code != 0 || r.Stdout != "hi there\n" {
		t.Fatalf("exit %d, stdout %q\nstderr: %s", r.Code, r.Stdout, r.Stderr)
	}
	r = run(t, e, "--entrypoint", "nope")
	if r.Code != 125 || !strings.Contains(r.Stderr, `masen: no entrypoint "nope" in the profile`) {
		t.Errorf("unknown: exit %d\nstderr: %s", r.Code, r.Stderr)
	}
	r = run(t, e)
	if r.Code != 125 || !strings.Contains(r.Stderr, "masen: choosing an entrypoint needs a terminal; use --entrypoint NAME or give a program") {
		t.Errorf("menu without a terminal: exit %d\nstderr: %s", r.Code, r.Stderr)
	}
}

func TestSingleEntrypointRunsDirectly(t *testing.T) {
	e := newEnv(t)
	e.writeProfile(t, "entrypoints:\n  - name: only\n    command: [echo, single]\n")
	r := run(t, e)
	if r.Code != 0 || r.Stdout != "single\n" {
		t.Fatalf("exit %d, stdout %q\nstderr: %s", r.Code, r.Stdout, r.Stderr)
	}
}
