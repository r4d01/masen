package sandboxinit

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func TestUsage(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{"masen", "__init"},
		{"masen", "__init", "--"},
		{"masen", "__init", "x", "y"},
		{"masen", "run", "--", "x"},
	} {
		if got := Main(args); got != 125 {
			t.Errorf("Main(%q) = %d, want 125", args, got)
		}
	}
}

func TestUsageStartsWithMasen(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = w
	code := Main([]string{"masen", "__init"})
	os.Stderr = old
	w.Close()
	out, _ := io.ReadAll(r)
	if code != 125 || !strings.HasPrefix(string(out), "masen: usage: masen __init") {
		t.Errorf("code %d, stderr %q", code, out)
	}
}

func TestParseArgs(t *testing.T) {
	for _, tc := range []struct {
		args []string
		prog []string
		ok   bool
	}{
		{[]string{"masen", "__init", "--", "x"}, []string{"x"}, true},
		{[]string{"masen", "__init", "--", "x", "y"}, []string{"x", "y"}, true},
		{[]string{"masen", "__init", "--"}, nil, false},
		{[]string{"masen", "__init", "x"}, nil, false},
	} {
		prog, ok := parseArgs(tc.args)
		if ok != tc.ok || (ok && (len(prog) != len(tc.prog) || prog[0] != tc.prog[0])) {
			t.Errorf("parseArgs(%q) = %q %v", tc.args, prog, ok)
		}
	}
}

func TestStatusCode(t *testing.T) {
	for _, tc := range []struct {
		name   string
		script string
		want   int
	}{
		{"normal exit", "exit 0", 0},
		{"non-zero exit", "exit 7", 7},
		{"signal", "kill -9 $$", 137},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command("sh", "-c", tc.script)
			_ = cmd.Run() // the test examines the exit status
			if got := statusCode(unix.WaitStatus(cmd.ProcessState.Sys().(syscall.WaitStatus))); got != tc.want {
				t.Errorf("statusCode = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestLaunchErrorStaysOnOneLine(t *testing.T) {
	var b strings.Builder
	launchError(&b, "bad\nname", errors.New("fork/exec bad\nname: no such file"))
	want := "masen: bad\\x0aname: fork/exec bad\\x0aname: no such file\n"
	if b.String() != want {
		t.Fatalf("got %q, want %q", b.String(), want)
	}
	b.Reset()
	launchError(&b, "missing", errors.New(`exec: "missing": executable file not found in $PATH`))
	if want := "masen: missing: exec: \"missing\": executable file not found in $PATH\n"; b.String() != want {
		t.Fatalf("got %q, want %q", b.String(), want)
	}
}
