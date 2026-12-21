//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// refRun runs masen like runOptsIn, but in the directory dir and not in the
// working directory.
func refRun(t *testing.T, e *testEnv, dir string, args ...string) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, masenBin, args...)
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + e.Home, "PATH=" + os.Getenv("PATH"), "NO_COLOR=1"}
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err := cmd.Run()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("running masen: %v", err)
		}
		code = ee.ExitCode()
	}
	if ctx.Err() != nil {
		t.Fatalf("masen %v timed out\nstderr: %s", args, se.String())
	}
	return result{Code: code, Stdout: so.String(), Stderr: se.String()}
}

// refWantRefused checks that the exit code is 125 and that stderr contains every fragment.
func refWantRefused(t *testing.T, r result, fragments ...string) {
	t.Helper()
	if r.Code != 125 {
		t.Errorf("exit code %d, want 125\nstderr: %s", r.Code, r.Stderr)
	}
	for _, f := range fragments {
		if !strings.Contains(r.Stderr, f) {
			t.Errorf("stderr does not contain %q:\n%s", f, r.Stderr)
		}
	}
}

func refWantOK(t *testing.T, r result) {
	t.Helper()
	if r.Code != 0 {
		t.Errorf("exit code %d, want 0\nstderr: %s", r.Code, r.Stderr)
	}
}

// refProjectModes is the one way to select a project file: the project file of the working directory.
var refProjectModes = []struct {
	name string
	// path returns the project file to create and the masen arguments that load it.
	path func(e *testEnv) (string, []string)
}{
	{"directory", func(e *testEnv) (string, []string) {
		return e.projectPath(), []string{"true"}
	}},
}

func refWrite(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte("allow: [example.com]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func TestRefProjectFile(t *testing.T) {
	for _, m := range refProjectModes {
		t.Run(m.name, func(t *testing.T) {
			t.Run("symlink", func(t *testing.T) {
				e := newEnv(t)
				path, args := m.path(e)
				real := filepath.Join(e.Home, "real.yaml")
				refWrite(t, real, 0o600)
				if err := os.Symlink(real, path); err != nil {
					t.Fatal(err)
				}
				before := listing(t, e.Home)
				r := run(t, e, args...)
				refWantRefused(t, r, path, "symlink", "replace the symlink with a regular file")
				sameListing(t, e.Home, before)
			})
			t.Run("hardlink", func(t *testing.T) {
				e := newEnv(t)
				path, args := m.path(e)
				refWrite(t, path, 0o600)
				if err := os.Link(path, filepath.Join(e.Home, "other.yaml")); err != nil {
					t.Fatal(err)
				}
				before := listing(t, e.Home)
				r := run(t, e, args...)
				refWantRefused(t, r, path, "hardlink", "remove the extra hardlink")
				sameListing(t, e.Home, before)
			})
			for _, mode := range []os.FileMode{0o664, 0o646} {
				t.Run(mode.String(), func(t *testing.T) {
					e := newEnv(t)
					path, args := m.path(e)
					refWrite(t, path, mode)
					before := listing(t, e.Home)
					r := run(t, e, args...)
					refWantRefused(t, r, path, "writable by group or others", "chmod go-w "+path)
					sameListing(t, e.Home, before)
				})
			}
			for _, mode := range []os.FileMode{0o600, 0o755} {
				t.Run("accepted "+mode.String(), func(t *testing.T) {
					e := newEnv(t)
					path, args := m.path(e)
					refWrite(t, path, mode)
					before := listing(t, e.Home)
					r := run(t, e, args...)
					refWantOK(t, r)
					sameListing(t, e.Home, before)
				})
			}
			t.Run("larger than 1 MiB", func(t *testing.T) {
				e := newEnv(t)
				path, args := m.path(e)
				body := "# " + strings.Repeat("x", 1<<20) + "\n"
				if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
				before := listing(t, e.Home)
				r := run(t, e, args...)
				refWantRefused(t, r, path, "larger than", "shorten the project file to 1 MiB or less")
				sameListing(t, e.Home, before)
			})
		})
	}
}

func TestRefProjectDirs(t *testing.T) {
	for _, bits := range []os.FileMode{0o770, 0o707} {
		for _, f := range []struct {
			name string
			dir  func(e *testEnv) string
		}{
			{"config directory", func(e *testEnv) string { return e.ConfigDir }},
			{".config", func(e *testEnv) string { return filepath.Dir(e.ConfigDir) }},
			{"home", func(e *testEnv) string { return e.Home }},
		} {
			t.Run(f.name+" "+bits.String(), func(t *testing.T) {
				e := newEnv(t)
				d := f.dir(e)
				if err := os.Chmod(d, bits); err != nil {
					t.Fatal(err)
				}
				before := listing(t, e.WorkDir)
				r := run(t, e, "true")
				refWantRefused(t, r, d, "writable by group or others", "chmod go-w "+d)
				sameListing(t, e.WorkDir, before)
			})
		}
	}
}

// A test cannot set the owner to another user without privileges. These
// tests skip unless chown works (the user is root).
func TestRefOwnership(t *testing.T) {
	const other = 65534
	t.Run("project file", func(t *testing.T) {
		e := newEnv(t)
		path := e.projectPath()
		refWrite(t, path, 0o600)
		if err := os.Lchown(path, other, -1); err != nil {
			t.Skipf("cannot give the project file to another user without privileges: %v", err)
		}
		r := run(t, e, "true")
		refWantRefused(t, r, path, "not owned by you", "chown $USER "+path)
	})
	t.Run("config directory", func(t *testing.T) {
		e := newEnv(t)
		if err := os.Lchown(e.ConfigDir, other, -1); err != nil {
			t.Skipf("cannot give the directory to another user without privileges: %v", err)
		}
		r := run(t, e, "true")
		refWantRefused(t, r, e.ConfigDir, "not owned by you", "chown $USER "+e.ConfigDir)
	})
}

func TestRefProjectDirOverlap(t *testing.T) {
	const fix = "mount ~/.config ro or overlay instead of rw"
	t.Run("rw mounts", func(t *testing.T) {
		for _, p := range []func(e *testEnv) string{
			func(e *testEnv) string { return filepath.Dir(e.ConfigDir) },
			func(e *testEnv) string { return e.ConfigDir },
		} {
			e := newEnv(t)
			m := p(e)
			before := listing(t, e.Home)
			r := run(t, e, "--mount", m+":rw", "true")
			refWantRefused(t, r, "overlaps the config directory", fix)
			sameListing(t, e.Home, before)
			for _, mode := range []string{"ro", "overlay"} {
				if mode == "overlay" {
					needOverlay(t)
				}
				refWantOK(t, run(t, e, "--mount", m+":"+mode, "true"))
			}
		}
	})
	t.Run("working directory", func(t *testing.T) {
		for _, exists := range []bool{true, false} {
			name := "config directory exists"
			if !exists {
				name = "config directory missing"
			}
			t.Run(name, func(t *testing.T) {
				e := newEnv(t)
				if !exists {
					if err := os.Remove(e.ConfigDir); err != nil {
						t.Fatal(err)
					}
				}
				cfg := filepath.Dir(e.ConfigDir)
				before := listing(t, e.Home)
				r := refRun(t, e, cfg, "true")
				refWantRefused(t, r, "the working directory", "overlaps the config directory", "run masen from a directory")
				sameListing(t, e.Home, before)
			})
		}
	})
}

func TestRefUnsafeCurrentDirs(t *testing.T) {
	e := newEnv(t)
	dirs := []string{e.Home, filepath.Dir(e.Home), "/", "/usr", "/etc", "/tmp", "/run"}
	for _, d := range dirs {
		t.Run(d, func(t *testing.T) {
			before := listing(t, e.Home)
			r := refRun(t, e, d, "true")
			refWantRefused(t, r, "masen: ", "the working directory", "run masen from a directory below your home")
			if d != "/" && !strings.Contains(r.Stderr, d) {
				t.Errorf("stderr does not name %s:\n%s", d, r.Stderr)
			}
			sameListing(t, e.Home, before)
		})
	}
}

// TestRefFIFOProjectFile checks that masen refuses a FIFO as the project file and does not open it.
// Masen must not hang and must not read the FIFO. The time limit of run fails a hang.
func TestRefFIFOProjectFile(t *testing.T) {
	for _, m := range refProjectModes {
		t.Run(m.name, func(t *testing.T) {
			e := newEnv(t)
			path, args := m.path(e)
			if err := unix.Mkfifo(path, 0o644); err != nil {
				t.Fatal(err)
			}
			before := listing(t, e.Home)
			r := run(t, e, args...)
			refWantRefused(t, r, path, "not a regular file", "replace it with a regular file")
			sameListing(t, e.Home, before)
		})
	}
}
