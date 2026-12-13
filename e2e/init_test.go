//go:build e2e

package e2e

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/r4d01/masen/internal/profile"
)

func TestInitClone(t *testing.T) {
	e := newEnv(t)
	if err := os.MkdirAll(filepath.Join(e.Home, "initdata"), 0o700); err != nil {
		t.Fatal(err)
	}
	e.writeProfile(t, "# first profile\nmounts:\n  ~/initdata: ro\nallow:\n  - example.com\nenv: [FOO]\n")
	first := e.Project
	firstPath := e.profilePath()
	firstBytes, _ := os.ReadFile(firstPath)
	second := filepath.Join(e.Home, "second")
	if err := os.MkdirAll(second, 0o700); err != nil {
		t.Fatal(err)
	}

	tm := startPTY(t)
	r := startIn(t, e, second, tm, nil, "--init")
	startAwait(t, tm, "the clone question", "Clone existing? [y/n] ")
	tm.send(t, "y\n")
	startAwait(t, tm, "the clone list", "Clone (arrows move")
	startAwait(t, tm, "the first folder in the list", first)
	tm.send(t, "\r")
	startAwait(t, tm, "the save prompt", "save it unchanged? [y/N] ")
	tm.send(t, "y\n")
	if code := r.wait(t, tm); code != 0 {
		t.Fatalf("exit %d; output:\n%q", code, tm.finish(t))
	}
	out := tm.finish(t)

	newPath := filepath.Join(e.Profile, profile.FileName(second))
	if !strings.Contains(out, "masen: cloning "+first) || !strings.Contains(out, "saved "+newPath) {
		t.Errorf("missing cloning or saved line in %q", out)
	}
	if strings.Contains(out, "left out") {
		t.Errorf("unexpected left-out note in %q", out)
	}
	editPerm(t, newPath, 0o600)
	got, err := os.ReadFile(newPath)
	if err != nil {
		t.Fatal(err)
	}
	p1, err := profile.Parse(firstBytes)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := profile.Parse(got)
	if err != nil {
		t.Fatalf("clone does not parse: %v\n%s", err, got)
	}
	if p2.ID != first+"-"+second {
		t.Errorf("profileId %q, want %q", p2.ID, first+"-"+second)
	}
	if !reflect.DeepEqual(p1.Mounts, p2.Mounts) || !reflect.DeepEqual(p1.Allow, p2.Allow) || !reflect.DeepEqual(p1.Env, p2.Env) {
		t.Errorf("clone differs from the source:\n%s", got)
	}
	idLine := "profileId: " + strconv.Quote(first) + "\n"
	suffix := strings.Replace(string(firstBytes), idLine, "profileId: "+strconv.Quote(first+"-"+second)+"\n", 1)
	if !strings.HasSuffix(string(got), suffix) {
		t.Errorf("clone does not end with the source:\n%s", got)
	}
	head := strings.TrimSuffix(string(got), suffix)
	if head == "" {
		t.Error("no new first lines")
	}
	for _, l := range strings.Split(strings.TrimSuffix(head, "\n"), "\n") {
		if !strings.HasPrefix(l, "#") {
			t.Errorf("new first line %q is not a comment", l)
		}
	}
	seen, err := os.ReadFile(r.seen)
	if err != nil || !bytes.Equal(seen, got) {
		t.Errorf("editor saw %q (err %v), want the saved bytes", seen, err)
	}
	after, _ := os.ReadFile(firstPath)
	if !bytes.Equal(after, firstBytes) {
		t.Errorf("first profile changed: %q", after)
	}
}

func TestInitOverwriteDeclined(t *testing.T) {
	e := newEnv(t)
	e.writeProfile(t, "env: [FOO]\n")
	before, _ := os.ReadFile(e.profilePath())
	tm := startPTY(t)
	r := startInit(t, e, tm)
	startAwait(t, tm, "the overwrite question", "already exists and will be overwritten. Continue? [y/N] ")
	tm.send(t, "n\n")
	if code := r.wait(t, tm); code != 125 {
		t.Fatalf("exit %d, want 125; output:\n%q", code, tm.finish(t))
	}
	out := tm.finish(t)
	if !strings.Contains(out, e.profilePath()) || !strings.Contains(out, " not changed") {
		t.Errorf("output %q", out)
	}
	after, _ := os.ReadFile(e.profilePath())
	if !bytes.Equal(after, before) {
		t.Errorf("profile changed: %q", after)
	}
	if _, err := os.Stat(r.record); err == nil {
		t.Error("the editor ran")
	}
	editEmpty(t, r.tmp)
}

func TestInitNoTerminal(t *testing.T) {
	e := newEnv(t)
	ed := editScript(t, t.TempDir(), "true")
	before := listing(t, e.Home)
	res := editRun(t, e, e.Project, []string{"EDITOR=" + ed}, "--init")
	want := "masen: --init needs a terminal; " + e.profilePath() + " not changed"
	if res.Code != 125 || strings.TrimSpace(res.Stderr) != want {
		t.Errorf("exit %d, stderr %q, want 125 and %q", res.Code, res.Stderr, want)
	}
	sameListing(t, e.Home, before)
	if _, err := os.Stat(filepath.Join(filepath.Dir(ed), "record")); err == nil {
		t.Error("the editor ran")
	}
}

func TestInitInSandbox(t *testing.T) {
	needOverlay(t)
	e := newEnv(t)
	ed := editScript(t, e.Project, "true")
	e.writeProfile(t, "env: [EDITOR]\n")
	before := listing(t, e.Profile)
	outer, _ := os.ReadFile(e.profilePath())
	prog := `/run/masen/masen --init; echo "inner=$?"; cat "$HOME/.config/masen/` + filepath.Base(e.profilePath()) + `"`
	tm := startPTY(t)
	r := startIn(t, e, e.Project, tm, []string{"EDITOR=" + ed}, "sh", "-c", prog)
	startAwait(t, tm, "the inner starter menu", "Start from")
	tm.send(t, "\r")
	if code := r.wait(t, tm); code != 0 {
		t.Fatalf("outer exit %d; output:\n%q", code, tm.finish(t))
	}
	out := tm.finish(t)
	if !strings.Contains(out, "saved ") || !strings.Contains(out, "inner=0") ||
		!strings.Contains(out, "profileId: "+strconv.Quote(e.Project)) {
		t.Errorf("unexpected output:\n%q", out)
	}
	editHostUnchanged(t, e, before, outer)
}
