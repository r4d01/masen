//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// editRun runs masen in dir with EDITOR and TMPDIR set and nothing else but
// HOME, PATH and NO_COLOR (no VISUAL, so the host's editor never leaks in).
func editRun(t *testing.T, e *testEnv, dir string, env []string, args ...string) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, masenBin, args...)
	cmd.Dir = dir
	cmd.Env = append([]string{"HOME=" + e.Home, "PATH=" + os.Getenv("PATH"), "NO_COLOR=1"}, env...)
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
		t.Fatalf("masen %v timed out after %v\nstderr: %s", args, runTimeout, se.String())
	}
	return result{Code: code, Stdout: so.String(), Stderr: se.String()}
}

// editScript writes an executable editor script into dir. It records its
// arguments in dir/record, then runs body ($last is the copy to edit).
func editScript(t *testing.T, dir, body string) string {
	t.Helper()
	p := filepath.Join(dir, "editor.sh")
	src := "#!/bin/sh\nprintf '%s\\n' \"$@\" >> '" + filepath.Join(dir, "record") + "'\n" +
		"for last; do :; done\n" + body + "\n"
	if err := os.WriteFile(p, []byte(src), 0o700); err != nil {
		t.Fatal(err)
	}
	return p
}

// editEmpty fails unless dir has no entries.
func editEmpty(t *testing.T, dir string) {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != 0 {
		var names []string
		for _, en := range ents {
			names = append(names, en.Name())
		}
		t.Errorf("%s is not empty: %v", dir, names)
	}
}

func editPerm(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != want {
		t.Errorf("%s has mode %v, want %v", path, fi.Mode().Perm(), want)
	}
}

const editYAML = "profileId: x\nmounts:\n  ~/data: ro\n"

func TestEditNewDefaultProfile(t *testing.T) {
	e := newEnv(t)
	if err := os.RemoveAll(filepath.Join(e.Home, ".config")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(e.Home, "data"), 0o700); err != nil {
		t.Fatal(err)
	}
	sd, tmp := t.TempDir(), t.TempDir()
	ed := editScript(t, sd, "printf 'profileId: x\\nmounts:\\n  ~/data: ro\\n' > \"$last\"")
	env := []string{"EDITOR=" + ed, "TMPDIR=" + tmp}
	r := editRun(t, e, e.Project, env, "--edit")
	if r.Code != 125 || r.Stdout != "" || r.Stderr != "masen: no profile for "+e.Project+"; run masen --init\n" {
		t.Fatalf("edit without a profile: exit %d, stdout %q, stderr %q", r.Code, r.Stdout, r.Stderr)
	}
	if _, err := os.Stat(filepath.Join(e.Home, ".config")); !os.IsNotExist(err) {
		t.Errorf("~/.config was created: %v", err)
	}
	editEmpty(t, tmp)
	if c := editRun(t, e, e.Project, env, "--create"); c.Code != 0 {
		t.Fatalf("create: exit %d, stderr %q", c.Code, c.Stderr)
	}
	r = editRun(t, e, e.Project, env, "--edit")
	if r.Code != 0 || r.Stdout != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q", r.Code, r.Stdout, r.Stderr)
	}
	if !strings.Contains(r.Stderr, "saved ") {
		t.Errorf("no saved line: %q", r.Stderr)
	}
	files, _ := filepath.Glob(filepath.Join(e.Home, ".config", "masen", "project-*.yaml"))
	if len(files) != 1 {
		t.Fatalf("want one project-*.yaml, found %v", files)
	}
	if !strings.Contains(r.Stderr, "saved "+files[0]) {
		t.Errorf("saved line does not name %s: %q", files[0], r.Stderr)
	}
	editPerm(t, filepath.Join(e.Home, ".config"), 0o700)
	editPerm(t, filepath.Join(e.Home, ".config", "masen"), 0o700)
	editPerm(t, files[0], 0o600)
	editEmpty(t, tmp)

	d := run(t, e, "--dry-run", "true")
	if d.Code != 0 {
		t.Fatalf("dry-run exit %d: %s", d.Code, d.Stderr)
	}
	if !strings.Contains(d.Stderr, "Profile: "+files[0]) {
		t.Errorf("summary does not show the profile: %s", d.Stderr)
	}
	found := false
	for _, l := range strings.Split(d.Stderr, "\n") {
		if strings.Contains(l, filepath.Join(e.Home, "data")) && regexp.MustCompile(`\bro\b`).MatchString(l) && strings.Contains(l, "profile") {
			found = true
		}
	}
	if !found {
		t.Errorf("no mount line for the saved mount: %s", d.Stderr)
	}
}

func TestEditInHomeRefused(t *testing.T) {
	e := newEnv(t)
	before := listing(t, e.Home)
	sd, tmp := t.TempDir(), t.TempDir()
	ed := editScript(t, sd, "exit 0")
	r := editRun(t, e, e.Home, []string{"EDITOR=" + ed, "TMPDIR=" + tmp}, "--edit")
	if r.Code != 125 || !strings.Contains(r.Stderr, "masen does not run in "+e.Home+"; work in a project folder below it") {
		t.Errorf("exit %d, stderr %q", r.Code, r.Stderr)
	}
	if _, err := os.Stat(filepath.Join(sd, "record")); err == nil {
		t.Error("an editor was started")
	}
	sameListing(t, e.Home, before)
	editEmpty(t, tmp)
}

func TestEditUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"--edit", "--mount", "x"},
		{"--edit", "--dry-run"},
		{"--edit", "true"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			e := newEnv(t)
			before := listing(t, e.Home)
			sd, tmp := t.TempDir(), t.TempDir()
			ed := editScript(t, sd, "exit 0")
			r := editRun(t, e, e.Project, []string{"EDITOR=" + ed, "TMPDIR=" + tmp}, args...)
			if r.Code != 125 || !strings.Contains(r.Stderr, "masen: --edit takes no other option") {
				t.Errorf("exit %d, stderr %q", r.Code, r.Stderr)
			}
			if _, err := os.Stat(filepath.Join(sd, "record")); err == nil {
				t.Error("an editor was started")
			}
			sameListing(t, e.Home, before)
			editEmpty(t, tmp)
		})
	}
}

func TestEditFailingEditor(t *testing.T) {
	e := newEnv(t)
	e.writeProfile(t, "")
	before := listing(t, e.Home)
	sd, tmp := t.TempDir(), t.TempDir()
	ed := editScript(t, sd, "exit 3")
	r := editRun(t, e, e.Project, []string{"EDITOR=" + ed, "TMPDIR=" + tmp}, "--edit")
	if r.Code != 125 || !strings.Contains(r.Stderr, "masen: editor exited with status 3;") || !strings.Contains(r.Stderr, "not changed") {
		t.Errorf("exit %d, stderr %q", r.Code, r.Stderr)
	}
	sameListing(t, e.Home, before)
	editEmpty(t, tmp)
}

// editInSandbox runs masen --edit inside a sandbox. The editor script and its
// record live in the project folder. withRO mounts the profile folder ro.
func editInSandbox(t *testing.T, withRO bool) (e *testEnv, r result, before []string, outerBytes []byte) {
	t.Helper()
	e = newEnv(t)
	ed := editScript(t, e.Project, "printf 'profileId: x\\nmounts:\\n  ~/data: ro\\n' > \"$last\"")
	outer := "env: [EDITOR]\n"
	if withRO {
		outer += "mounts:\n  ~/.config/masen: ro\n"
	}
	e.writeProfile(t, outer)
	before = listing(t, e.Profile)
	outerBytes, _ = os.ReadFile(e.profilePath())
	prog := `/run/masen/masen --edit; echo "inner=$?"; cat "$HOME/.config/masen/` + filepath.Base(e.profilePath()) + `" 2>/dev/null; true`
	r = editRun(t, e, e.Project, []string{"EDITOR=" + ed}, "sh", "-c", prog)
	return
}

func editHostUnchanged(t *testing.T, e *testEnv, before []string, outerBytes []byte) {
	t.Helper()
	sameListing(t, e.Profile, before)
	got, _ := os.ReadFile(e.profilePath())
	if !bytes.Equal(got, outerBytes) {
		t.Errorf("outer profile bytes changed: %q", got)
	}
}

func TestEditInSandboxReadOnlyProfileFolder(t *testing.T) {
	e, r, before, ob := editInSandbox(t, true)
	if r.Code != 0 {
		t.Fatalf("outer exit %d, stderr %q", r.Code, r.Stderr)
	}
	if strings.Contains(r.Stdout, "inner=0") || !strings.Contains(r.Stdout, "inner=") {
		t.Errorf("inner edit should fail: stdout %q", r.Stdout)
	}
	if strings.Contains(r.Stderr, "saved ") {
		t.Errorf("inner edit saved: %q", r.Stderr)
	}
	if !strings.Contains(r.Stderr, "masen:") || !strings.Contains(r.Stderr, filepath.Base(e.profilePath())) {
		t.Errorf("stderr lacks the inner error: %q", r.Stderr)
	}
	editHostUnchanged(t, e, before, ob)
}

func TestEditInSandboxNoMount(t *testing.T) {
	e, r, before, ob := editInSandbox(t, false)
	if r.Code != 0 {
		t.Fatalf("outer exit %d, stderr %q", r.Code, r.Stderr)
	}
	if !strings.Contains(r.Stdout, "inner=125") || strings.Contains(r.Stdout, editYAML) {
		t.Errorf("stdout %q", r.Stdout)
	}
	if !strings.Contains(r.Stderr, "no profile for "+e.Project+"; run masen --init") || strings.Contains(r.Stderr, "saved ") {
		t.Errorf("stderr %q", r.Stderr)
	}
	editHostUnchanged(t, e, before, ob)
}
