//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// profilesProject has a file in each of two directories of the home. The top
// level mounts "shared". The profile "creds" mounts "secret". The entrypoint
// "plain" has no profile and "cred" uses "creds". The home is empty in the
// sandbox, so a directory is visible only if a mount gives it.
const profilesProject = `
mounts:
  HOME/shared: ro
profiles:
  - name: creds
    mounts:
      HOME/secret: ro
    allow: [api.example.com]
entrypoints:
  - name: plain
    command: [sh, -c, 'cat HOME/shared/f; cat HOME/secret/f 2>/dev/null; true']
  - name: cred
    command: [sh, -c, 'cat HOME/shared/f; cat HOME/secret/f']
    use: [creds]
`

func profilesEnv(t *testing.T) *testEnv {
	t.Helper()
	e := newEnv(t)
	for _, d := range []string{"shared", "secret"} {
		dir := filepath.Join(e.Home, d)
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "f"), []byte(d+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	e.writeProject(t, strings.ReplaceAll(profilesProject, "HOME", e.Home))
	return e
}

func TestEntrypointGetsOnlyItsProfiles(t *testing.T) {
	e := profilesEnv(t)
	r := run(t, e, "--entrypoint", "cred")
	if r.Code != 0 || r.Stdout != "shared\nsecret\n" {
		t.Errorf("cred: exit %d, stdout %q\nstderr: %s", r.Code, r.Stdout, r.Stderr)
	}
	if !strings.Contains(r.Stderr, "api.example.com  profile creds") {
		t.Errorf("cred summary lacks the profile source:\n%s", r.Stderr)
	}
	r = run(t, e, "--entrypoint", "plain")
	if r.Code != 0 || r.Stdout != "shared\n" {
		t.Errorf("plain: exit %d, stdout %q\nstderr: %s", r.Code, r.Stdout, r.Stderr)
	}
	r = run(t, e, "cat", filepath.Join(e.Home, "secret", "f"))
	if r.Code == 0 || strings.Contains(r.Stdout, "secret") {
		t.Errorf("program: exit %d, stdout %q", r.Code, r.Stdout)
	}
	if strings.Contains(r.Stderr, "api.example.com") {
		t.Errorf("program summary shows a profile grant:\n%s", r.Stderr)
	}
}

func TestInspectEntrypointShowsRunSummary(t *testing.T) {
	e := profilesEnv(t)
	run1 := run(t, e, "--entrypoint", "cred")
	insp := run(t, e, "--inspect", "--entrypoint", "cred")
	if insp.Code != 0 || insp.Stderr != run1.Stderr+"No ports opened. No program started.\n" {
		t.Errorf("inspect exit %d\nstderr:\n%s\nrun stderr:\n%s", insp.Code, insp.Stderr, run1.Stderr)
	}
	list := run(t, e, "--inspect")
	for _, want := range []string{"Preview for masen PROGRAM (top level only).\n", "To preview an entrypoint, run masen --inspect --entrypoint NAME\n", "  plain  top level only\n", "  cred  uses creds\n"} {
		if !strings.Contains(list.Stderr, want) {
			t.Errorf("--inspect lacks %q:\n%s", want, list.Stderr)
		}
	}
}

func TestRunRefusesEntrypointConflict(t *testing.T) {
	e := profilesEnv(t)
	e.writeProject(t, "mounts:\n  "+e.Home+"/shared: ro\nprofiles:\n  - name: wide\n    mounts:\n      "+e.Home+"/shared: rw\nentrypoints:\n  - name: bad\n    command: ['true']\n    use: [wide]\n")
	r := run(t, e, "true")
	want := "masen: " + e.projectPath() + ": entrypoint bad: mount \"" + e.Home + "/shared\" (top level, ro) and \"" + e.Home + "/shared\" (profile wide, rw) both resolve to " + e.Home + "/shared with different modes; use one mode\n"
	if r.Code != 125 || r.Stderr != want {
		t.Errorf("exit %d\nstderr: %q\nwant:   %q", r.Code, r.Stderr, want)
	}
}

func TestMissingMountNamesSecondProfile(t *testing.T) {
	e := profilesEnv(t)
	missing := filepath.Join(e.Home, "missing")
	e.writeProject(t, "profiles:\n  - name: first\n    mounts:\n      "+e.Home+"/shared: ro\n  - name: second\n    mounts:\n      "+missing+": ro\nentrypoints:\n  - name: both\n    command: ['true']\n    use: [first, second]\n")
	want := "masen: profile second: mount \"" + missing + "\": " + missing + " does not exist. Check the path or update the profile with masen --edit\n"
	for _, args := range [][]string{{"--inspect", "--entrypoint", "both"}, {"--entrypoint", "both"}} {
		r := run(t, e, args...)
		if r.Code != 125 || r.Stderr != want {
			t.Errorf("%v: exit %d\nstderr: %q\nwant:   %q", args, r.Code, r.Stderr, want)
		}
	}
}

func TestUnreadableOverlayFileNamesProfile(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can read a file with mode 000")
	}
	e := newEnv(t)
	notes := filepath.Join(e.Home, "notes")
	if err := os.WriteFile(notes, []byte("x"), 0o000); err != nil {
		t.Fatal(err)
	}
	e.writeProject(t, "profiles:\n  - name: tools\n    mounts:\n      "+notes+": overlay\nentrypoints:\n  - name: t\n    command: ['true']\n    use: [tools]\n")
	want := "masen: profile tools: mount " + notes + ": open " + notes + ": permission denied\n"
	r := run(t, e, "--entrypoint", "t")
	if r.Code != 125 || r.Stderr != want {
		t.Errorf("exit %d\nstderr: %q\nwant:   %q", r.Code, r.Stderr, want)
	}
	r = run(t, e, "--mount", notes+":overlay", "true")
	want = "masen: mount " + notes + ": open " + notes + ": permission denied\n"
	if r.Code != 125 || r.Stderr != want {
		t.Errorf("--mount: exit %d\nstderr: %q\nwant:   %q", r.Code, r.Stderr, want)
	}
}
