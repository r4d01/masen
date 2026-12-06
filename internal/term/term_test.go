package term

import (
	"os"
	"testing"
)

func TestStartWithoutTerminalPassesThrough(t *testing.T) {
	var files [3]*os.File
	for i := range files {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { r.Close(); w.Close() })
		files[i] = w
	}
	r, err := Start(files[0], files[1], files[2])
	if err != nil {
		t.Fatal(err)
	}
	if r.Stdin() != files[0] || r.Stdout() != files[1] || r.Stderr() != files[2] {
		t.Fatal("non-terminal descriptors must pass through unchanged")
	}
	r.Stop()
	r.Stop()
	r.Restore()
}

func TestOpenPTY(t *testing.T) {
	m, s, err := openPTY()
	if err != nil {
		t.Skipf("no pseudo-terminal available: %v", err)
	}
	defer m.Close()
	defer s.Close()
	if !isTerminal(s) {
		t.Fatal("slave is not a terminal")
	}
	if isTerminal(nil) {
		t.Fatal("nil is not a terminal")
	}
}
