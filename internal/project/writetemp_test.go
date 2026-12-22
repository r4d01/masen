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
		// Change only the soft limit and restore it, so that Go can write
		// the coverage data when the test ends.
		var original syscall.Rlimit
		if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &original); err != nil {
			t.Fatal(err)
		}
		lim := original
		lim.Cur = 256
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &lim); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &original); err != nil {
				t.Error(err)
			}
		}()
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
