package project

import (
	"bytes"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"testing"
)

// A failed write leaves no partial file in the directory. Only a child process
// sets the write limit.
func TestWriteTempFailureLeavesNothing(t *testing.T) {
	if dir := os.Getenv("MASEN_WRITETEMP_DIR"); dir != "" {
		signal.Ignore(syscall.SIGXFSZ)
		lim := syscall.Rlimit{Cur: 256, Max: 256}
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &lim); err != nil {
			t.Fatal(err)
		}
		if _, err := writeTemp(dir, "p.yaml", bytes.Repeat([]byte("x"), 728), 0o600); err == nil {
			t.Fatal("writeTemp succeeded under the write limit")
		}
		return
	}
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestWriteTempFailureLeavesNothing$")
	cmd.Env = append(os.Environ(), "MASEN_WRITETEMP_DIR="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child: %v\n%s", err, out)
	}
	if got := listing(t, dir); len(got) != 0 {
		t.Errorf("directory not empty: %v", got)
	}
}
