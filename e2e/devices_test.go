//go:build e2e

package e2e

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/r4d01/masen/internal/spec"
)

// deviceLink makes ~/devlink, a symlink to /dev/null, in the temporary home.
// It is outside the project, so the symlink check doesn't apply.
func deviceLink(t *testing.T, e *testEnv) string {
	t.Helper()
	p := filepath.Join(e.Home, "devlink")
	if err := os.Symlink("/dev/null", p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDeviceDevMode(t *testing.T) {
	for _, via := range fsVia {
		t.Run(via, func(t *testing.T) {
			e := newEnv(t)
			deviceLink(t, e)
			opts := fsArgs(t, e, via, fsEntry{"~/devlink", "dev"})
			r := fsRunSh(t, e, opts, `echo x > "$HOME/devlink" && cat "$HOME/devlink" && echo ok`)
			fsWantOK(t, r, "ok\n")

			d := run(t, e, append(opts, "--dry-run", "true")...)
			if d.Code != 0 {
				t.Fatalf("dry run: exit code %d\n%s", d.Code, d.Stderr)
			}
			var line string
			for _, l := range strings.Split(d.Stderr, "\n") {
				if strings.Contains(l, "devlink") && strings.Contains(l, " dev ") {
					line = l
				}
			}
			if !strings.Contains(line, "character device") {
				t.Errorf("no devlink line with dev and character device:\n%s", d.Stderr)
			}
			if n := strings.Count(d.Stderr, "dev: a mode does not limit a device;"); n != 1 {
				t.Errorf("the dev note appears %d times, want 1:\n%s", n, d.Stderr)
			}
		})
	}
}

func TestDeviceOpenRealDevice(t *testing.T) {
	path := ""
	for _, p := range []string{"/dev/fuse", "/dev/net/tun"} {
		f, err := os.OpenFile(p, os.O_RDWR|unix.O_NONBLOCK, 0)
		if err == nil {
			f.Close()
			path = p
			break
		}
	}
	if path == "" {
		t.Skip("neither /dev/fuse nor /dev/net/tun exists and can be opened for reading and writing by this user")
	}
	e := newEnv(t)
	r := run(t, e, "--mount", path+":dev", "sh", "-c", fmt.Sprintf("exec 3<>%s && echo opened", path))
	fsWantOK(t, r, "opened\n")
}

func TestDeviceFolderNodev(t *testing.T) {
	if _, err := os.Stat("/dev/net/tun"); err != nil {
		t.Skip("/dev/net/tun does not exist")
	}
	e := newEnv(t)
	r := run(t, e, "--mount", "/dev/net:ro", "sh", "-c",
		"test -e /dev/net/tun && echo visible; (exec 3<>/dev/net/tun) 2>&1; echo done")
	if r.Code != 0 || !strings.Contains(r.Stdout, "visible") || !strings.Contains(r.Stdout, "Permission denied") {
		t.Errorf("exit code %d, stdout %q; want /dev/net/tun visible and \"Permission denied\"\nstderr: %s", r.Code, r.Stdout, r.Stderr)
	}
}

func TestDeviceRefusals(t *testing.T) {
	e := newEnv(t)
	link := deviceLink(t, e)
	marker := filepath.Join(e.Project, "ran-marker")
	file := filepath.Join(e.Home, "plainfile")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(e.Home, "plainfolder")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	sockDir, err := os.MkdirTemp("", "dv")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(sockDir) })
	sock := filepath.Join(sockDir, "s")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })

	cases := []struct {
		name  string
		mount string
		words []string
	}{
		{"dev null", "/dev/null:dev", []string{"/dev/null", "the sandbox's own /dev node"}},
		{"dev pts", "/dev/pts:dev", []string{"/dev/pts", "the sandbox's own /dev node"}},
		{"ro on device", link + ":ro", []string{link, "can only be mounted with dev", link + ": dev"}},
		{"hide on device", link + ":hide", []string{link, "can only be mounted with dev", link + ": dev"}},
		{"dev on folder", folder + ":dev", []string{folder, "dev needs a device node", "a folder", "one entry per device"}},
		{"dev on file", file + ":dev", []string{file, "dev needs a device node", "a regular file", "use ro, rw, overlay or hide"}},
		{"dev on socket", sock + ":dev", []string{sock, "dev needs a device node", "a socket", "use ro, rw, overlay or hide"}},
		{"missing", "/dev/masen-missing:dev", []string{"/dev/masen-missing", "does not exist"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := run(t, e, "--mount", c.mount, "sh", "-c", "touch ran-marker")
			fsWantRefused(t, r, c.words...)
			if fsExists(marker) {
				t.Errorf("the program ran: %s exists", marker)
			}
		})
	}
}

func TestDeviceOverlayFIFO(t *testing.T) {
	e := newEnv(t)
	fifo := filepath.Join(e.Home, "fifo")
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, dry := range []bool{false, true} {
		name := "run"
		args := []string{"--mount", fifo + ":overlay"}
		if dry {
			name = "dry-run"
			args = append(args, "--dry-run")
		}
		t.Run(name, func(t *testing.T) {
			r := run(t, e, append(args, "true")...)
			fsWantRefused(t, r, fifo, "overlay needs a regular file or a folder", "a FIFO", "use ro, rw or hide")
		})
	}
}

// deviceCovered reports whether /dev/rel is a node of spec.DevNodes or below
// a Subtree node.
func deviceCovered(dir, name string) bool {
	p := dir + "/" + name
	for _, n := range spec.DevNodes {
		if p == n.Path || (n.Subtree && strings.HasPrefix(p, n.Path+"/")) {
			return true
		}
	}
	return false
}

func TestDeviceDevListComplete(t *testing.T) {
	const script = `echo devlist-begin; ls -A /dev; echo --; ls -A /dev/pts; echo --; ls -A /dev/shm`
	check := func(t *testing.T, out string) {
		t.Helper()
		out = strings.ReplaceAll(out, "\r\n", "\n")
		// On a terminal, masen's own warning and summary share the output.
		i := strings.LastIndex(out, "devlist-begin\n")
		if i < 0 {
			t.Fatalf("the listing is missing:\n%q", out)
		}
		out = out[i+len("devlist-begin\n"):]
		parts := strings.Split(out, "--\n")
		if len(parts) != 3 {
			t.Fatalf("expected three listings, got %d:\n%q", len(parts), out)
		}
		for i, dir := range []string{"/dev", "/dev/pts", "/dev/shm"} {
			for _, n := range strings.Fields(parts[i]) {
				if !deviceCovered(dir, n) {
					t.Errorf("%s/%s is in the sandbox but not covered by spec.DevNodes: update spec.DevNodes (internal/spec/devnodes.go)", dir, n)
				}
			}
		}
	}
	t.Run("no terminal", func(t *testing.T) {
		e := newEnv(t)
		r := run(t, e, "sh", "-c", script)
		if r.Code != 0 {
			t.Fatalf("exit code %d\nstderr: %s", r.Code, r.Stderr)
		}
		check(t, r.Stdout)
	})
	t.Run("terminal", func(t *testing.T) {
		e := newEnv(t)
		var code int
		out := withPTY(t, func(slave *os.File) {
			r := runOptsIn(t, e, runOpts{Stdin: slave, Stdout: slave, Stderr: slave}, "sh", "-c", script)
			code = r.Code
		})
		if code != 0 {
			t.Fatalf("exit code %d\noutput: %s", code, out)
		}
		check(t, out)
	})
}
