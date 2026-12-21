//go:build e2e

package e2e

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspect(t *testing.T) {
	e := newEnv(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port
	var body strings.Builder
	fmt.Fprintf(&body, "ports: [\"%d:3000\"]\nentrypoints:\n", port)
	for i := 1; i <= 24; i++ {
		fmt.Fprintf(&body, "  - name: run%02d\n    command: [echo, hidden-arg]\n", i)
	}
	e.writeProfile(t, body.String())
	r := run(t, e, "--inspect")
	if r.Code != 0 {
		t.Fatalf("exit %d\nstderr: %s", r.Code, r.Stderr)
	}
	for _, want := range []string{"run01, run02", "run24\n", fmt.Sprintf("Planned port: 127.0.0.1:%d -> sandbox 3000", port), "No ports opened. No program started.", "Project rw  " + e.Project + "  profile loaded\n"} {
		if !strings.Contains(r.Stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, r.Stderr)
		}
	}
	if r.Stdout != "" || strings.Contains(r.Stderr, "hidden-arg") || strings.Contains(r.Stderr, "\x1b") {
		t.Errorf("stdout %q, stderr:\n%s", r.Stdout, r.Stderr)
	}
}

func TestInspectNoMarkerAndRefusals(t *testing.T) {
	e := newEnv(t)
	marker := filepath.Join(e.Project, "marker")
	e.writeProfile(t, "entrypoints:\n  - name: only\n    command: [touch, "+marker+"]\n")
	if r := run(t, e, "--inspect", "--mount", "..:ro"); r.Code != 0 || !strings.Contains(r.Stderr, "Entrypoints: only") {
		t.Fatalf("exit %d\nstderr: %s", r.Code, r.Stderr)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("marker created")
	}
	for args, want := range map[string]string{"--inspect true": "--inspect takes no program", "--inspect --entrypoint only": "--inspect takes no --entrypoint"} {
		if r := run(t, e, strings.Fields(args)...); r.Code != 125 || !strings.Contains(r.Stderr, want) {
			t.Errorf("%s: exit %d\nstderr: %s", args, r.Code, r.Stderr)
		}
	}
}

func TestInspectWithoutProfile(t *testing.T) {
	e := newEnv(t)
	r := run(t, e, "--inspect")
	if r.Code != 0 || !strings.Contains(r.Stderr, "Project rw  "+e.Project+"  no profile, defaults apply\n") {
		t.Fatalf("exit %d\nstderr: %s", r.Code, r.Stderr)
	}
}
