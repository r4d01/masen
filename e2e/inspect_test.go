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
	e.writeProject(t, body.String())
	r := run(t, e, "--inspect")
	if r.Code != 0 {
		t.Fatalf("exit %d\nstderr: %s", r.Code, r.Stderr)
	}
	for _, want := range []string{"Preview for masen PROGRAM (top level only).\n", "To preview an entrypoint, run masen --inspect --entrypoint NAME\n", "  run01  top level only\n", "  run24  top level only\n", fmt.Sprintf("127.0.0.1:%d -> sandbox 3000", port), "No ports opened. No program started.", "Working directory rw  " + e.WorkDir + "  project file loaded\n"} {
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
	marker := filepath.Join(e.WorkDir, "marker")
	e.writeProject(t, "entrypoints:\n  - name: only\n    command: [touch, "+marker+"]\n")
	if r := run(t, e, "--inspect", "--mount", "..:ro"); r.Code != 0 || !strings.Contains(r.Stderr, "  only  top level only") || !strings.Contains(r.Stderr, "To preview an entrypoint with the same options, add --entrypoint only to your command\n") {
		t.Fatalf("exit %d\nstderr: %s", r.Code, r.Stderr)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("marker created")
	}
	for args, want := range map[string]string{"--inspect true": "--inspect takes no program", "--inspect --edit": "--edit takes no other option"} {
		if r := run(t, e, strings.Fields(args)...); r.Code != 125 || !strings.Contains(r.Stderr, want) {
			t.Errorf("%s: exit %d\nstderr: %s", args, r.Code, r.Stderr)
		}
	}
}

func TestInspectWithoutProject(t *testing.T) {
	e := newEnv(t)
	r := run(t, e, "--inspect")
	if r.Code != 0 || !strings.Contains(r.Stderr, "Working directory rw  "+e.WorkDir+"  no project file, defaults apply\n") {
		t.Fatalf("exit %d\nstderr: %s", r.Code, r.Stderr)
	}
}
