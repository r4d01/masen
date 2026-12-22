//go:build e2e

package e2e

import (
	"os"
	"os/exec"
	"reflect"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
	"strings"
	"testing"
)

func TestEntrypoint(t *testing.T) {
	e := newEnv(t)
	e.writeProject(t, "entrypoints:\n  - name: hello\n    command: [sh, -c, 'echo hi $0', there]\n  - name: other\n    command: ['true']\n")
	r := run(t, e, "--entrypoint", "hello")
	if r.Code != 0 || r.Stdout != "hi there\n" {
		t.Fatalf("exit %d, stdout %q\nstderr: %s", r.Code, r.Stdout, r.Stderr)
	}
	r = run(t, e, "--entrypoint", "nope")
	if r.Code != 125 || !strings.Contains(r.Stderr, `masen: no entrypoint "nope" in the project file; entrypoints: hello, other`) {
		t.Errorf("unknown: exit %d\nstderr: %s", r.Code, r.Stderr)
	}
	r = run(t, e)
	if r.Code != 125 || !strings.Contains(r.Stderr, "masen: choosing an entrypoint needs a terminal; use --entrypoint NAME or give a program; entrypoints: hello, other") {
		t.Errorf("menu without a terminal: exit %d\nstderr: %s", r.Code, r.Stderr)
	}
}

func TestSingleEntrypointRunsDirectly(t *testing.T) {
	e := newEnv(t)
	e.writeProject(t, "entrypoints:\n  - name: only\n    command: [echo, single]\n")
	r := run(t, e)
	if r.Code != 0 || r.Stdout != "single\n" {
		t.Fatalf("exit %d, stdout %q\nstderr: %s", r.Code, r.Stdout, r.Stderr)
	}
}

// TestMenuSignalEndsMasenBySignal sends a signal to masen when its menu
// shows on a terminal. Masen must release the terminal and end by that
// signal. Then the parent sees the signal and not an exit code.
func TestMenuSignalEndsMasenBySignal(t *testing.T) {
	for _, tc := range []struct {
		sig     syscall.Signal
		ignored bool // the parent ignored the signal before it started masen
	}{
		{syscall.SIGTERM, false}, {syscall.SIGHUP, false}, {syscall.SIGINT, false}, {syscall.SIGQUIT, false},
		{syscall.SIGHUP, true}, {syscall.SIGINT, true},
	} {
		sig := tc.sig
		name := sig.String()
		if tc.ignored {
			name += " ignored"
		}
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.writeProject(t, "entrypoints:\n  - name: one\n    command: ['true']\n  - name: two\n    command: ['true']\n")
			master, slave := openPTY(t)
			defer master.Close()
			defer slave.Close()
			ws := &unix.Winsize{Row: 24, Col: 80}
			if err := unix.IoctlSetWinsize(int(slave.Fd()), unix.TIOCSWINSZ, ws); err != nil {
				t.Fatal(err)
			}
			before, err := term.GetState(int(slave.Fd()))
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(masenBin)
			if tc.ignored {
				cmd = exec.Command("sh", "-c", `trap '' "$1"; exec "$2"`, "sh", strings.TrimPrefix(sig.String(), "SIG"), masenBin)
			}
			cmd.Dir = e.WorkDir
			cmd.Env = []string{"HOME=" + e.Home, "PATH=" + os.Getenv("PATH"), "NO_COLOR=1"}
			cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			exited := make(chan error, 1)
			go func() { exited <- cmd.Wait() }()
			t.Cleanup(func() { cmd.Process.Kill() })

			// The menu draws the footer after it subscribes to signals.
			drawn := make(chan struct{})
			go func() {
				var got []byte
				buf := make([]byte, 256)
				for !strings.Contains(string(got), "changes the list") {
					n, err := master.Read(buf)
					if err != nil {
						return
					}
					got = append(got, buf[:n]...)
				}
				close(drawn)
			}()
			select {
			case <-drawn:
			case <-time.After(30 * time.Second):
				t.Fatal("the menu was not drawn")
			}
			cmd.Process.Signal(sig)
			limit := 30 * time.Second
			if tc.ignored {
				limit = 3 * time.Second
			}
			select {
			case err := <-exited:
				ee, ok := err.(*exec.ExitError)
				if !ok {
					t.Fatalf("masen ended with %v", err)
				}
				ws := ee.Sys().(syscall.WaitStatus)
				switch {
				case tc.ignored:
					if !(ws.Signaled() && ws.Signal() == sig) && ws.ExitStatus() != 128+int(sig) {
						t.Fatalf("masen ended with %v, want %v or exit %d", err, sig, 128+int(sig))
					}
				case sig == syscall.SIGQUIT && ws.ExitStatus() != 131,
					sig != syscall.SIGQUIT && (!ws.Signaled() || ws.Signal() != sig):
					t.Fatalf("masen ended with %v, want %v", err, sig)
				}
			case <-time.After(limit):
				t.Fatal("masen did not end")
			}
			after, _ := term.GetState(int(slave.Fd()))
			if !reflect.DeepEqual(before, after) {
				t.Error("terminal settings changed")
			}
		})
	}
}

// TestLaunchErrorsStayOnOneLine runs programs whose names hold a newline. The
// diagnostic must use one line and keep its exit code.
func TestLaunchErrorsStayOnOneLine(t *testing.T) {
	e := newEnv(t)
	script := e.WorkDir + "/dir\nname"
	if err := os.Mkdir(script, 0o755); err != nil {
		t.Fatal(err)
	}
	script += "/script"
	if err := os.WriteFile(script, []byte("#!/not-installed/interp\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		prog string
		code int
	}{
		{"missing name", "bad\nname", 127},
		{"missing interpreter", script, 126},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := run(t, e, tc.prog)
			if r.Code != tc.code {
				t.Fatalf("exit %d, want %d\nstderr: %s", r.Code, tc.code, r.Stderr)
			}
			// The summary comes first. The launch error is the last line, and no
			// line holds the text after the newline of the name.
			lines := strings.Split(strings.TrimSuffix(r.Stderr, "\n"), "\n")
			last := lines[len(lines)-1]
			if !strings.HasPrefix(last, "masen: ") || !strings.Contains(last, `\x0a`) || strings.HasPrefix(last, "name") || strings.Contains(r.Stderr, "\nname") {
				t.Errorf("want one escaped line, got %q", r.Stderr)
			}
		})
	}
}
