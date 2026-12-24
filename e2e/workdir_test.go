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

// wdWrite makes the program try to write "new" in the working directory.
const wdWrite = `if echo x > new 2>/dev/null; then echo WROTE; else echo DENIED; fi`

func TestWorkdirModeEffect(t *testing.T) {
	needOverlay(t)
	for _, c := range []struct {
		mode, out string
		kept      bool
	}{
		{"ro", "DENIED\n", false},
		{"overlay", "WROTE\n", false},
		{"rw", "WROTE\n", true},
	} {
		t.Run(c.mode, func(t *testing.T) {
			e := wdEnv(t)
			r := refRun(t, e, e.Home, "--workdir", "project:"+c.mode, "sh", "-c", wdWrite)
			refWantOK(t, r)
			if r.Stdout != c.out {
				t.Errorf("stdout %q, want %q", r.Stdout, c.out)
			}
			if got := fsExists(filepath.Join(e.WorkDir, "new")); got != c.kept {
				t.Errorf("file kept on the host: %v, want %v", got, c.kept)
			}
			if !strings.Contains(r.Stderr, "Working directory "+c.mode+"  "+e.WorkDir) {
				t.Errorf("summary does not show the mode %s:\n%s", c.mode, r.Stderr)
			}
			r = refRun(t, e, e.Home, "--workdir", "project:"+c.mode, "--inspect")
			refWantOK(t, r)
			if !strings.Contains(r.Stderr, "Working directory "+c.mode+"  "+e.WorkDir) {
				t.Errorf("inspect does not show the mode %s:\n%s", c.mode, r.Stderr)
			}
		})
	}
}

func TestWorkdirNoModeKeepsProjectMode(t *testing.T) {
	e := wdEnv(t)
	e.writeProject(t, "mounts:\n  .: ro\n")
	r := refRun(t, e, e.Home, "--workdir", "project", "sh", "-c", wdWrite)
	refWantOK(t, r)
	if r.Stdout != "DENIED\n" || fsExists(filepath.Join(e.WorkDir, "new")) {
		t.Errorf("the project file mode ro did not apply: stdout %q", r.Stdout)
	}
	if !strings.Contains(r.Stderr, "Working directory ro  "+e.WorkDir) {
		t.Errorf("summary does not show ro:\n%s", r.Stderr)
	}
	// The same mode merges.
	r = refRun(t, e, e.Home, "--workdir", "project:ro", "sh", "-c", wdWrite)
	refWantOK(t, r)
	if r.Stdout != "DENIED\n" {
		t.Errorf("stdout %q", r.Stdout)
	}
}

func TestWorkdirModeConflicts(t *testing.T) {
	e := wdEnv(t)
	e.writeProject(t, "mounts:\n  .: ro\n")
	// The top level says ro, so rw is an error and never an override.
	r := refRun(t, e, e.Home, "--workdir", "project:rw", "true")
	refWantRefused(t, r, "top level", "command line")
	if fsExists(filepath.Join(e.WorkDir, "new")) {
		t.Error("masen ran the program")
	}
	// A --mount entry with another mode.
	r = refRun(t, e, e.Home, "--workdir", "project:ro", "--mount", "project:rw", "true")
	refWantRefused(t, r, "command line")
	e.writeProject(t, "allow: [example.com]\n")
	r = refRun(t, e, e.Home, "--workdir", "project:ro", "--mount", "project:rw", "true")
	refWantRefused(t, r, "command line")
	r = refRun(t, e, e.Home, "--workdir", "project:rw", "--mount", "project:rw", "true")
	refWantOK(t, r)
}

func TestWorkdirModeProfileConflict(t *testing.T) {
	e := wdEnv(t)
	e.writeProject(t, "profiles:\n  - name: p\n    mounts:\n      .: ro\nentrypoints:\n  - name: ep\n    use: [p]\n    command: ['true']\n")
	r := refRun(t, e, e.Home, "--workdir", "project:rw", "--entrypoint", "ep")
	refWantRefused(t, r, "profile p", "command line")
	r = refRun(t, e, e.Home, "--workdir", "project:ro", "--entrypoint", "ep")
	refWantOK(t, r)
}

func TestWorkdirModeErrors(t *testing.T) {
	e := wdEnv(t)
	fsMkdir(t, filepath.Join(e.Home, "a:b"))
	modes := "(use ro, overlay or rw)"
	for _, c := range []struct{ name, arg, want string }{
		{"hide", "project:hide", `"hide" is not a working directory mode ` + modes},
		{"dev", "project:dev", `"dev" is not a working directory mode ` + modes},
		{"unknown", "project:xx", `"xx" is not a working directory mode ` + modes},
		{"empty mode", "project:", `"" is not a working directory mode ` + modes},
		{"colon path without mode", "a:b", `"b" is not a working directory mode ` + modes + "; a path containing a colon needs an explicit mode, for example PATH:rw"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := refRun(t, e, e.Home, "--workdir", c.arg, "true")
			refWantRefused(t, r, "masen: --workdir", c.want, "Try masen --help")
		})
	}
	r := refRun(t, e, e.Home, "--workdir", ":rw", "true")
	refWantRefused(t, r, "masen: --workdir needs a directory. Try masen --help")
}

func TestWorkdirColonPath(t *testing.T) {
	e := wdEnv(t)
	dir := filepath.Join(e.Home, "a:b")
	fsWrite(t, filepath.Join(dir, "here"), "COLON\n")
	r := refRun(t, e, e.Home, "--workdir", "a:b:rw", "sh", "-c", "pwd; cat here")
	refWantOK(t, r)
	if r.Stdout != dir+"\nCOLON\n" {
		t.Errorf("stdout %q", r.Stdout)
	}
}

func TestWorkdirModeLink(t *testing.T) {
	e := wdEnv(t)
	fsSymlink(t, "project", filepath.Join(e.Home, "lnk"))
	r := refRun(t, e, e.Home, "--workdir", "lnk:ro", "sh", "-c", "pwd; "+wdWrite)
	refWantOK(t, r)
	if r.Stdout != e.WorkDir+"\nDENIED\n" {
		t.Errorf("stdout %q", r.Stdout)
	}
}

func TestWorkdirModeKeepsChecks(t *testing.T) {
	e := wdEnv(t)
	for _, mode := range []string{"ro", "overlay", "rw"} {
		t.Run(mode, func(t *testing.T) {
			r := refRun(t, e, e.Home, "--workdir", e.Home+":"+mode, "true")
			refWantRefused(t, r, "your home directory or contains it")
			r = refRun(t, e, e.Home, "--workdir", ".config/masen:"+mode, "true")
			refWantRefused(t, r, "overlaps the config directory")
			r = refRun(t, e, e.Home, "--workdir", "/usr:"+mode, "true")
			refWantRefused(t, r, "is a system directory")
		})
	}
}

// wdEditEnv is the editor environment for --edit and --import tests. The
// editor script appends a line to the copy that it gets.
func wdEditEnv(t *testing.T) (env []string, tmp, record string) {
	t.Helper()
	sd, tmp := t.TempDir(), t.TempDir()
	ed := editScript(t, sd, `echo "# edited" >> "$last"`)
	return []string{"EDITOR=" + ed, "TMPDIR=" + tmp}, tmp, filepath.Join(sd, "record")
}

func TestWorkdirEditFromHome(t *testing.T) {
	for _, args := range [][]string{{"--workdir", "project", "--edit"}, {"--edit", "--workdir", "project"}, {"--edit", "--workdir=project"}} {
		e := wdEnv(t)
		e.writeProject(t, "mounts:\n  .: rw\n")
		env, tmp, record := wdEditEnv(t)
		r := importRun(t, e, e.Home, env, "y\n", args...)
		if r.Code != 0 || !strings.Contains(r.Stderr, "saved "+e.projectPath()) {
			t.Fatalf("%v: exit %d, stderr %q", args, r.Code, r.Stderr)
		}
		if got := readFile(t, e.projectPath()); got != "mounts:\n  .: rw\n# edited\n" {
			t.Errorf("%v: saved %q", args, got)
		}
		if rec := readFile(t, record); !strings.HasPrefix(rec, tmp) {
			t.Errorf("%v: the editor got %q, want a file in %s", args, rec, tmp)
		}
	}
}

func TestWorkdirEditWithoutProjectFile(t *testing.T) {
	e := wdEnv(t)
	r := refRun(t, e, e.Home, "--workdir", "project", "--edit")
	refWantRefused(t, r, "no project file for "+e.WorkDir)
}

func TestWorkdirImportTemplateFromHome(t *testing.T) {
	for _, args := range [][]string{{"--workdir", "project", "--import", "t.yaml.tmpl"}, {"--import", "t.yaml.tmpl", "--workdir", "project"}} {
		e := wdEnv(t)
		fsWrite(t, filepath.Join(e.Home, "t.yaml.tmpl"), "mounts:\n  ${masen.WorkingDirectory}: ro\n")
		env, _, _ := wdEditEnv(t)
		r := importRun(t, e, e.Home, env, "y\n", args...)
		if r.Code != 0 {
			t.Fatalf("%v: exit %d, stderr %q", args, r.Code, r.Stderr)
		}
		want := "# masen project file for " + e.WorkDir + "\nmounts:\n  ${masen.WorkingDirectory}: ro\n# edited\n"
		if got := readFile(t, e.projectPath()); got != want {
			t.Errorf("%v: saved %q, want %q", args, got, want)
		}
	}
}

func TestWorkdirImportDirectoryFromHome(t *testing.T) {
	e := wdEnv(t)
	fsMkdir(t, filepath.Join(e.Home, "left", "sub"))
	fsMkdir(t, filepath.Join(e.Home, "right", "sub"))
	fsSymlink(t, "../right/sub", filepath.Join(e.Home, "left", "link"))
	other := filepath.Join(e.Home, "other")
	right := filepath.Join(e.Home, "right")
	e.writeProjectOf(t, other, "# masen project file for "+other+"\nmounts:\n  .: ro\n")
	e.writeProjectOf(t, right, "# masen project file for "+right+"\nmounts:\n  .: overlay\n")
	for _, c := range []struct{ name, src, want string }{
		{"relative", "other", "ro"},
		{"link and dotdot", "left/link/..", "overlay"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_ = os.Remove(e.projectPath())
			env, _, _ := wdEditEnv(t)
			r := importRun(t, e, e.Home, env, "y\n", "--workdir", "project", "--import", c.src)
			if r.Code != 0 {
				t.Fatalf("exit %d, stderr %q", r.Code, r.Stderr)
			}
			want := "# masen project file for " + e.WorkDir + "\nmounts:\n  .: " + c.want + "\n# edited\n"
			if got := readFile(t, e.projectPath()); got != want {
				t.Errorf("saved %q, want %q", got, want)
			}
		})
	}
}

func TestWorkdirEditImportRefusals(t *testing.T) {
	for _, cmd := range [][]string{{"--edit"}, {"--import", "t.yaml.tmpl"}} {
		for _, c := range []struct {
			name string
			args []string
			want string
		}{
			{"home", []string{"--workdir", "."}, "does not run in"},
			{"twice", []string{"--workdir", "project", "--workdir", "project"}, "--workdir can be given only once"},
			{"empty", []string{"--workdir", ""}, "--workdir needs a directory"},
			{"missing", []string{"--workdir", "nodir"}, "nodir"},
			{"file", []string{"--workdir", "here"}, "here"},
			{"mode", []string{"--workdir", "project:ro"}, "takes no mode for --workdir"},
			{"mount", []string{"--workdir", "project", "--mount", "mydata"}, "takes no other option except --workdir"},
		} {
			t.Run(cmd[0]+" "+c.name, func(t *testing.T) {
				e := wdEnv(t)
				fsWrite(t, filepath.Join(e.Home, "t.yaml.tmpl"), "mounts: {}\n")
				fsWrite(t, filepath.Join(e.Home, "here"), "")
				env, tmp, _ := wdEditEnv(t)
				r := importRun(t, e, e.Home, env, "y\n", append(append([]string{}, c.args...), cmd...)...)
				refWantRefused(t, r, c.want)
				if fsExists(e.projectPath()) {
					t.Error("masen created the project file")
				}
				editEmpty(t, tmp)
			})
		}
	}
}
