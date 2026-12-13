package profile

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/r4d01/masen/internal/spec"
	"golang.org/x/sys/unix"
)

const cwd = "/home/you/src/other"

func TestCandidates(t *testing.T) {
	home, dir := setup(t)
	uid := os.Geteuid()
	good := "project-" + strings.Repeat("a", 32) + ".yaml"
	write(t, filepath.Join(dir, good), "profileId: a\n", 0o600)
	write(t, filepath.Join(dir, FileName(cwd)), "profileId: own\n", 0o600)
	write(t, filepath.Join(dir, "claude.yaml"), "profileId: c\n", 0o600)
	write(t, filepath.Join(dir, ".project-x.yaml"), "profileId: c\n", 0o600)
	write(t, filepath.Join(dir, "project-bad.yaml"), "bogus: 1\n", 0o600)
	write(t, filepath.Join(dir, "project-noid.yaml"), "mounts: {}\n", 0o600)
	write(t, filepath.Join(dir, "project-multi.yaml"), "profileId: |\n  x\n", 0o600)
	write(t, filepath.Join(dir, "project-gw.yaml"), "profileId: g\n", 0o660)
	if err := os.Symlink(filepath.Join(dir, good), filepath.Join(dir, "project-link.yaml")); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(filepath.Join(dir, "project-fifo.yaml"), 0o600); err != nil {
		t.Fatal(err)
	}
	type res struct {
		c    []Candidate
		left []string
		err  error
	}
	ch := make(chan res, 1)
	go func() {
		c, l, e := candidates(home, cwd, uid)
		ch <- res{c, l, e}
	}()
	var r res
	select {
	case r = <-ch:
	case <-time.After(5 * time.Second):
		t.Fatal("Candidates hangs")
	}
	if r.err != nil {
		t.Fatal(r.err)
	}
	if len(r.c) != 1 || r.c[0].File != good || r.c[0].Profile.ID != "a" || r.c[0].Path != filepath.Join(dir, good) || string(r.c[0].Data) != "profileId: a\n" {
		t.Errorf("candidates %+v", r.c)
	}
	want := []string{"project-bad.yaml", "project-fifo.yaml", "project-gw.yaml", "project-link.yaml", "project-multi.yaml", "project-noid.yaml"}
	if !reflect.DeepEqual(r.left, want) {
		t.Errorf("left out %v, want %v", r.left, want)
	}
}

func TestCandidatesFolder(t *testing.T) {
	home := t.TempDir()
	c, l, err := Candidates(home, cwd)
	if err != nil || len(c) != 0 || len(l) != 0 {
		t.Errorf("missing folder: %v %v %v", c, l, err)
	}
	// an unreadable folder is an error (not for root)
	home, dir := setup(t)
	if os.Geteuid() == 0 {
		t.Skip("root reads everything")
	}
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o755)
	if _, _, err := Candidates(home, cwd); err == nil {
		t.Error("want an error for an unreadable folder")
	}
	if _, _, err := Candidates("rel", cwd); err == nil {
		t.Error("want an error for a relative home")
	}
}

func TestCloneText(t *testing.T) {
	cases := map[string]string{
		"plain":      "profileId: /a/b\nmounts:\n  ~/.claude/projects/-a-b: rw\nallow:\n  - github.com\n",
		"quoted":     "profileId: \"/a/\\\"b\\n\"\nmounts:\n  ~/x: ro\n",
		"single":     "profileId: '/a/it''s'\n",
		"comment":    "profileId: /a/b   # my label\nenv:\n  - FOO\n",
		"not first":  "# c1\nmounts:\n  ~/.cache: ro # keep\n\nprofileId: \"/a: #b\"\nenv: [X]\n",
		"crlf":       "mounts: {}\r\nprofileId: /a/b # c\r\nenv: []\r\n",
		"no newline": "mounts: {}\nprofileId: /a/b",
	}
	for name, s := range cases {
		t.Run(name, func(t *testing.T) {
			p, err := Parse([]byte(s))
			if err != nil {
				t.Fatal(err)
			}
			c := Candidate{Data: []byte(s), Profile: p}
			out := CloneText(cwd, c)
			got, err := Parse(out)
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			wantP := p
			wantP.ID = p.ID + "-" + cwd
			got.IDLine, got.IDComment, wantP.IDLine, wantP.IDComment = 0, "", 0, ""
			if !reflect.DeepEqual(got, wantP) {
				t.Errorf("got %+v want %+v", got, wantP)
			}
			full, _ := Parse(out)
			if full.IDComment != p.IDComment {
				t.Errorf("comment %q, want %q", full.IDComment, p.IDComment)
			}
			ol := strings.Split(string(out), "\n")
			sl := strings.Split(s, "\n")
			head := len(ol) - len(sl)
			for i, l := range sl {
				if i+1 == p.IDLine {
					want := "profileId: " + strconv.Quote(p.ID+"-"+cwd)
					if p.IDComment != "" {
						want += " " + p.IDComment
					}
					if strings.HasSuffix(l, "\r") {
						want += "\r"
					}
					if ol[head+i] != want {
						t.Errorf("id line %q, want %q", ol[head+i], want)
					}
				} else if ol[head+i] != l {
					t.Errorf("line %d changed: %q vs %q", i+1, ol[head+i], l)
				}
			}
			if !bytes.HasPrefix(out, []byte(header(cwd)+"#\n# Cloned from the profile "+strconv.Quote(p.ID)+", copied")) {
				t.Errorf("head:\n%s", out)
			}
			if !strings.Contains(string(out[:len(out)-len(s)+0]), "folder-specific") {
				t.Error("no folder-specific note")
			}
		})
	}
}

func TestCloneTextSpecCheck(t *testing.T) {
	s := "profileId: /a/b\nmounts:\n  ~/x: ro\n  ~/y: rw\nallow:\n  - github.com\nenv:\n  - FOO\n"
	p, err := Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{cwd, "/a/b: #\"c\nd", "/ünï"} {
		got, err := Parse(CloneText(folder, Candidate{Data: []byte(s), Profile: p}))
		if err != nil || got.ID != "/a/b-"+folder {
			t.Fatalf("%q: %v %q", folder, err, got.ID)
		}
		var ms []spec.MountEntry
		for _, m := range got.Mounts {
			mode, _ := spec.ParseMode(m.Mode)
			ms = append(ms, spec.MountEntry{Path: m.Path, Mode: mode})
		}
		if err := spec.Check(ms, got.Allow, got.Env, "/home/u"); err != nil {
			t.Errorf("%q: %v", folder, err)
		}
	}
}
