//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// mpLayout creates the directories "left" and "right" next to the working
// directory. The link left/link points to ../right/sub. The files left/notes
// and right/notes have different contents.
func mpLayout(t *testing.T, e *testEnv) {
	t.Helper()
	fsWrite(t, filepath.Join(e.Home, "left", "notes"), "LEFT\n")
	fsWrite(t, filepath.Join(e.Home, "right", "notes"), "RIGHT\n")
	fsMkdir(t, filepath.Join(e.Home, "right", "sub"))
	fsSymlink(t, "../right/sub", filepath.Join(e.Home, "left", "link"))
}

// mpPaths returns the same file in the three ways to write a path.
func mpPaths(e *testEnv, rel string) map[string]string {
	return map[string]string{
		"relative": "../" + rel,
		"absolute": e.Home + "/" + rel, // not Join: it would clean the path
		"home":     "~/" + rel,
	}
}

// mpBoth runs masen in preview and in launch with the entries. It returns both results.
func mpBoth(t *testing.T, e *testEnv, via string, entries ...fsEntry) (preview, launch result) {
	t.Helper()
	opts := fsArgs(t, e, via, entries...)
	preview = run(t, e, append(append([]string{}, opts...), "--inspect")...)
	launch = run(t, e, append(append([]string{}, opts...), "cat", "/dev/null")...)
	return preview, launch
}

func TestMPAmbiguousPathsAreRefused(t *testing.T) {
	for _, via := range fsVia {
		for kind := range mpPaths(&testEnv{Home: "/H"}, "") {
			t.Run(via+"/"+kind, func(t *testing.T) {
				e := newEnv(t)
				mpLayout(t, e)
				p := mpPaths(e, "left/link/../notes")[kind]
				pre, launch := mpBoth(t, e, via, fsEntry{p, "ro"})
				for _, r := range []result{pre, launch} {
					if r.Code != 125 || !strings.Contains(r.Stderr, `mount "`+p+`" changes target after cleaning. Use the direct path`) {
						t.Errorf("exit code %d, want 125 and the target message\nstdout: %s\nstderr: %s", r.Code, r.Stdout, r.Stderr)
					}
				}
			})
		}
	}
}

func TestMPSecondSpellingIsRefused(t *testing.T) {
	e := newEnv(t)
	mpLayout(t, e)
	bad := "../left/link/../notes"
	e.writeProject(t, "mounts:\n  ../left/notes: ro\n  "+bad+": ro\n")
	for _, args := range [][]string{{"--inspect"}, {"cat", "/dev/null"}} {
		r := run(t, e, args...)
		fsWantRefused(t, r, `mount "`+bad+`" changes target after cleaning`)
	}
	// The same with the first spelling in the project file and the second on the command line.
	e.writeProject(t, "mounts:\n  ../left/notes: ro\n")
	r := run(t, e, "--mount", bad+":ro", "cat", "/dev/null")
	fsWantRefused(t, r, `mount "`+bad+`" changes target after cleaning`)
	r = run(t, e, "--mount", "../left/notes:ro", "--mount", bad+":ro", "--inspect")
	fsWantRefused(t, r, `mount "`+bad+`" changes target after cleaning`)
}

func TestMPNotADirectory(t *testing.T) {
	for _, via := range fsVia {
		for _, c := range []struct{ name, path, msg string }{
			{"slash", "../left/notes/", "/left/notes is not a directory"},
			{"dot", "../left/notes/.", "/left/notes is not a directory"},
			{"dotdot", "../left/notes/../notes", "/left/notes is not a directory"},
			{"missing", "../left/missing/../notes", "/left/missing does not exist"},
		} {
			t.Run(via+"/"+c.name, func(t *testing.T) {
				e := newEnv(t)
				mpLayout(t, e)
				pre, launch := mpBoth(t, e, via, fsEntry{c.path, "ro"})
				for _, r := range []result{pre, launch} {
					fsWantRefused(t, r, `mount "`+c.path+`"`, c.msg)
				}
			})
		}
	}
	e := newEnv(t)
	mpLayout(t, e)
	r := run(t, e, "--mount", "../left/missing/../notes:ro", "true")
	fsWantRefused(t, r, "or fix or drop this --mount")
}

func TestMPDirectParentsWork(t *testing.T) {
	for _, via := range fsVia {
		for kind := range mpPaths(&testEnv{Home: "/H"}, "") {
			t.Run(via+"/"+kind, func(t *testing.T) {
				e := newEnv(t)
				mpLayout(t, e)
				p := mpPaths(e, "right/sub/../notes")[kind]
				opts := fsArgs(t, e, via, fsEntry{p, "ro"})
				pre := run(t, e, append(append([]string{}, opts...), "--inspect")...)
				if pre.Code != 0 {
					t.Errorf("preview: exit code %d\n%s", pre.Code, pre.Stderr)
				}
				r := run(t, e, append(append([]string{}, opts...), "cat", filepath.Join(e.Home, "right", "notes"))...)
				fsWantOK(t, r, "RIGHT\n")
			})
		}
	}
}

func TestMPLinkBeforeDotDotInWritableDirectory(t *testing.T) {
	for _, via := range fsVia {
		t.Run(via, func(t *testing.T) {
			e := newEnv(t)
			fsWrite(t, filepath.Join(e.WorkDir, "x"), "x\n")
			fsMkdir(t, filepath.Join(e.WorkDir, "sub"))
			fsSymlink(t, "sub", filepath.Join(e.WorkDir, "link"))
			pre, launch := mpBoth(t, e, via, fsEntry{"link/../x", "ro"})
			for _, r := range []result{pre, launch} {
				fsWantRefused(t, r, "symlink", filepath.Join(e.WorkDir, "link"), "remove the symlink")
			}
		})
	}
}

func TestMPDotNeedsSearchPermission(t *testing.T) {
	for _, mode := range []os.FileMode{0o600, 0o700} {
		for _, via := range fsVia {
			t.Run(fmt.Sprintf("%o/%s", mode, via), func(t *testing.T) {
				e := newEnv(t)
				mpLayout(t, e)
				sub := filepath.Join(e.Home, "right", "sub")
				if err := os.Chmod(sub, mode); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { os.Chmod(sub, 0o700) })
				if _, err := os.Lstat(sub + "/."); err != nil && mode == 0o700 {
					t.Fatal(err)
				}
				blocked := mode == 0o600
				if _, err := os.Lstat(sub + "/."); blocked && err == nil {
					t.Skip("the account can search a directory without the permission")
				}
				for _, c := range []struct {
					path    string
					refused bool
				}{
					{"../right/sub/../notes", blocked},
					{"../right/sub/.", blocked},
					{"../right/notes", false},
					{"../right/sub/", false},
				} {
					pre, launch := mpBoth(t, e, via, fsEntry{c.path, "ro"})
					for _, r := range []result{pre, launch} {
						if c.refused != (r.Code == 125) || (!c.refused && r.Code != 0) {
							t.Errorf("%s: exit code %d, refused %v\nstderr: %s", c.path, r.Code, c.refused, r.Stderr)
						}
					}
				}
			})
		}
	}
}

func TestMPStartDirectoryMountIsRefused(t *testing.T) {
	e := newEnv(t)
	fsWrite(t, filepath.Join(e.Home, "mydata", "f"), "DATA\n")
	fsMkdir(t, filepath.Join(e.Home, "other"))
	fsSymlink(t, ".", filepath.Join(e.Home, "self"))
	want := `mount "%s" is the start directory ` + e.Home + ` or contains it, and the working directory is ` + e.WorkDir +
		`. To set the mode of the working directory, use --workdir PATH:MODE. To mount this directory, use its absolute path ` + e.Home
	for _, p := range []string{".", "./", "other/..", "self"} {
		for _, mode := range []string{"ro", "rw", "overlay", "hide"} {
			r := refRun(t, e, e.Home, "--workdir", "project", "--mount", p+":"+mode, "true")
			refWantRefused(t, r, fmt.Sprintf(want, p))
		}
	}
	r := refRun(t, e, e.Home, "--workdir", "project", "--mount", "..:ro", "true")
	refWantRefused(t, r, `mount ".." is the start directory `+e.Home)
	for _, p := range []string{"mydata", "other", "~/mydata", e.Home + "/mydata"} {
		r := refRun(t, e, e.Home, "--workdir", "project", "--mount", p+":ro", "true")
		refWantOK(t, r)
	}
}

func TestMPStartDirectoryMountWithoutDifferentWorkdir(t *testing.T) {
	e := newEnv(t)
	sub := filepath.Join(e.WorkDir, "sub")
	fsMkdir(t, sub)
	for _, c := range []struct {
		dir  string
		args []string
	}{
		{e.WorkDir, []string{"--mount", ".:ro", "true"}},
		{e.WorkDir, []string{"--workdir", ".", "--mount", ".:ro", "true"}},
		// The working directory contains the start directory. The --workdir mode is not refused.
		{sub, []string{"--workdir", "..:ro", "true"}},
	} {
		refWantOK(t, refRun(t, e, c.dir, c.args...))
	}
}
