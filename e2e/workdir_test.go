//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// wdEnv is a temporary home with the working directory "project", the
// directory "mydata" and the directory "other". The tests start masen in the
// home directory.
func wdEnv(t *testing.T) *testEnv {
	t.Helper()
	e := newEnv(t)
	fsWrite(t, filepath.Join(e.Home, "mydata", "f"), "DATA\n")
	fsWrite(t, filepath.Join(e.Home, "other", "g"), "OTHER\n")
	fsWrite(t, filepath.Join(e.WorkDir, "here"), "HERE\n")
	return e
}

func TestWorkdirFromHome(t *testing.T) {
	e := wdEnv(t)
	script := `pwd; cat here; cat ` + e.Home + `/mydata/f
if echo x > ` + e.Home + `/mydata/new 2>/dev/null; then echo WROTE; fi
ls -A ` + e.Home
	r := refRun(t, e, e.Home, "--workdir", "project", "--mount", "mydata:ro", "sh", "-c", script)
	refWantOK(t, r)
	want := e.WorkDir + "\nHERE\nDATA\nmydata\nproject\n"
	if r.Stdout != want {
		t.Errorf("stdout %q, want %q", r.Stdout, want)
	}
	if fsExists(filepath.Join(e.Home, "mydata", "new")) {
		t.Error("the program wrote to the read-only mount")
	}
}

func TestWorkdirSpellings(t *testing.T) {
	e := wdEnv(t)
	deep := filepath.Join(e.Home, "a", "b", "c")
	fsMkdir(t, deep)
	fsSymlink(t, "a/b/c", filepath.Join(e.Home, "lnk"))
	for _, c := range []struct{ name, arg, want string }{
		{"relative", "project", e.WorkDir},
		{"dot slash", "./project/", e.WorkDir},
		{"absolute", e.WorkDir, e.WorkDir},
		{"link", "lnk", deep},
		{"link then dotdot", "lnk/..", filepath.Join(e.Home, "a", "b")},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := refRun(t, e, e.Home, "--workdir", c.arg, "pwd")
			refWantOK(t, r)
			if r.Stdout != c.want+"\n" {
				t.Errorf("pwd %q, want %q", r.Stdout, c.want)
			}
			if !strings.Contains(r.Stderr, "Working directory rw  "+c.want) {
				t.Errorf("summary does not show %s:\n%s", c.want, r.Stderr)
			}
		})
	}
}

func TestWorkdirProjectFileAndMountPaths(t *testing.T) {
	e := wdEnv(t)
	fsWrite(t, filepath.Join(e.WorkDir, "inner", "p"), "INNER\n")
	// The relative path of the project file starts at the working directory.
	e.writeProject(t, "mounts:\n  inner: ro\n")
	r := refRun(t, e, e.Home, "--workdir", "project", "cat", e.WorkDir+"/inner/p")
	refWantOK(t, r)
	if !strings.Contains(r.Stderr, "project file loaded") {
		t.Errorf("project file of the working directory not loaded:\n%s", r.Stderr)
	}
	// A relative --mount path starts at the start directory.
	r = refRun(t, e, e.Home, "--workdir", "project", "--mount", "mydata", "cat", e.Home+"/mydata/f")
	refWantOK(t, r)
	if r.Stdout != "DATA\n" {
		t.Errorf("stdout %q", r.Stdout)
	}
	// "inner" exists in the working directory, not in the start directory.
	r = refRun(t, e, e.Home, "--workdir", "project", "--mount", "inner", "true")
	refWantRefused(t, r, "inner")
}

func TestWorkdirRefused(t *testing.T) {
	e := wdEnv(t)
	fsSymlink(t, ".", filepath.Join(e.WorkDir, "home-link"))
	fsSymlink(t, e.Home, filepath.Join(e.Home, "to-home"))
	fsSymlink(t, ".config/masen", filepath.Join(e.Home, "to-config"))
	for _, c := range []struct{ name, arg, want string }{
		{"home", e.Home, "your home directory or contains it"},
		{"home, relative", ".", "your home directory or contains it"},
		{"link to home", "to-home", "your home directory or contains it"},
		{"link and dotdot to home", "project/home-link/..", "your home directory or contains it"},
		{"parent of home", "..", "your home directory or contains it"},
		{"system directory", "/usr", "is a system directory"},
		{"config directory", ".config/masen", "overlaps the config directory"},
		{"link to config directory", "to-config", "overlaps the config directory"},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := listing(t, e.Home)
			r := refRun(t, e, e.Home, "--workdir", c.arg, "true")
			refWantRefused(t, r, "masen: ", c.want, "Fix: work in a directory")
			sameListing(t, e.Home, before)
		})
	}
}

func TestWorkdirSymlinkRulesStartAtStartDirectory(t *testing.T) {
	e := wdEnv(t)
	// The program plants this link in the working directory.
	fsSymlink(t, "../other", filepath.Join(e.WorkDir, "planted"))
	r := refRun(t, e, e.Home, "--workdir", "project", "--mount", "project/planted", "true")
	fsWantRefused(t, r, "planted")
	r = refRun(t, e, e.Home, "--workdir", "project", "--mount", "project/planted/g", "true")
	fsWantRefused(t, r, "planted")
}

func TestWorkdirHomeHiddenWithoutMount(t *testing.T) {
	e := wdEnv(t)
	// The start directory is the home directory. The workdir is below it.
	r := refRun(t, e, e.Home, "--workdir", "project", "sh", "-c", "ls -A "+e.Home+"; test -e "+e.Home+"/other && echo SEEN; true")
	refWantOK(t, r)
	if r.Stdout != "project\n" {
		t.Errorf("stdout %q, want only the working directory", r.Stdout)
	}
}

func TestWorkdirErrors(t *testing.T) {
	e := wdEnv(t)
	file := filepath.Join(e.Home, "afile")
	fsWrite(t, file, "x")
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"missing", []string{"--workdir", "nope", "true"}, "masen: --workdir nope: lstat " + e.Home + "/nope: no such file or directory"},
		{"file", []string{"--workdir", "afile", "true"}, "masen: --workdir afile is not a directory"},
		{"empty", []string{"--workdir", "", "true"}, "masen: --workdir needs a directory. Try masen --help"},
		{"no value", []string{"--workdir"}, "masen: --workdir needs a directory. Try masen --help"},
		{"twice", []string{"--workdir", "project", "--workdir", "other", "true"}, "masen: --workdir can be given only once. Try masen --help"},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := listing(t, e.Home)
			r := refRun(t, e, e.Home, c.args...)
			refWantRefused(t, r, c.want)
			sameListing(t, e.Home, before)
		})
	}
	if _, err := os.Stat(filepath.Join(e.Home, "nope")); err == nil {
		t.Error("masen created the missing directory")
	}
}

func TestWorkdirInspectHint(t *testing.T) {
	e := wdEnv(t)
	e.writeProject(t, "entrypoints:\n  - name: build\n    command: [echo, hi]\n")
	r := refRun(t, e, e.Home, "--workdir", "project", "--inspect")
	refWantOK(t, r)
	want := "To preview an entrypoint with the same options, add --entrypoint build to your command"
	if !strings.Contains(r.Stderr, want) {
		t.Errorf("stderr lacks %q:\n%s", want, r.Stderr)
	}
}
