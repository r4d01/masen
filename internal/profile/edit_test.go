package profile

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestParse(t *testing.T) {
	bad := map[string]string{
		"unknown field": "mount: {}\n",
		"bad mode":      "mounts:\n  a: rwx\n",
		"bad allow":     "allow: ['a b']\n",
		"bare ipv6":     "allow: ['::1']\n",
		"bad env":       "env: ['A-B']\n",
	}
	for name, c := range bad {
		if _, err := Parse([]byte(pid + c)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	p, err := Parse([]byte(pid + "mounts:\n  b: rw\n  a: ro\nallow: [a.com]\nenv: [X]\n"))
	if err != nil || len(p.Mounts) != 2 || p.Mounts[0].Path != "b" {
		t.Errorf("got %+v, %v", p, err)
	}
	if _, err := Parse(nil); !errors.Is(err, ErrNoProfileID) {
		t.Errorf("empty: %v", err)
	}
	_, err = Parse([]byte(pid + "# " + strings.Repeat("x", maxSize-1-len(pid))))
	if err == nil || !strings.Contains(err.Error(), "larger than 1048576 bytes") || !strings.Contains(err.Error(), "shorten the profile to 1 MiB or less") {
		t.Errorf("over 1 MiB: %v", err)
	}
	if _, err := Parse([]byte(pid + "# " + strings.Repeat("x", maxSize-2-len(pid)))); err != nil {
		t.Errorf("exactly 1 MiB: %v", err)
	}
}

func TestReadForEditRefusals(t *testing.T) {
	home, dir := setup(t)
	p := filepath.Join(dir, FileName("/x"))
	uid := os.Geteuid()

	os.Symlink(filepath.Join(home, "real.yaml"), p)
	_, err := ReadForEdit(home, "/x")
	wantRefusal(t, err, p, "symlink")
	os.Remove(p)

	os.Mkdir(p, 0o755)
	_, err = ReadForEdit(home, "/x")
	wantRefusal(t, err, p, "regular file")
	os.Remove(p)

	write(t, p, "", 0o600)
	os.Link(p, filepath.Join(home, "other"))
	_, err = ReadForEdit(home, "/x")
	wantRefusal(t, err, "remove the extra hardlink")
	os.Remove(filepath.Join(home, "other"))

	write(t, p, "", 0o664)
	_, err = ReadForEdit(home, "/x")
	wantRefusal(t, err, "chmod go-w "+p)
	write(t, p, "", 0o600)

	_, err = readForEdit(home, "/x", uid+1)
	wantRefusal(t, err, "chown $USER", dir)
	if err := checkFile(&unix.Stat_t{Mode: unix.S_IFREG, Nlink: 1}, p, uid+1); err == nil {
		t.Error("owner not checked")
	}

	write(t, p, "# "+strings.Repeat("x", maxSize-1), 0o600)
	_, err = ReadForEdit(home, "/x")
	wantRefusal(t, err, "larger than 1048576 bytes")
	os.Remove(p)

	if err := os.Chmod(dir, 0o775); err != nil {
		t.Fatal(err)
	}
	_, err = ReadForEdit(home, "/x")
	wantRefusal(t, err, "writable by group or others")
	os.Chmod(dir, 0o755)

}

func TestReadForEditFIFO(t *testing.T) {
	home, dir := setup(t)
	p := filepath.Join(dir, FileName("/x"))
	if err := unix.Mkfifo(p, 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := ReadForEdit(home, "/x"); done <- err }()
	select {
	case err := <-done:
		wantRefusal(t, err, p, "not a regular file")
	case <-time.After(5 * time.Second):
		t.Fatal("ReadForEdit did not return: the profile was opened")
	}
}

func TestReadForEditResults(t *testing.T) {
	home, dir := setup(t)
	// Invalid profile is returned with its bytes.
	p := filepath.Join(dir, FileName("/x"))
	write(t, p, "mount: nonsense\n", 0o640)
	o, err := ReadForEdit(home, "/x")
	if err != nil || !o.Exists || o.Path != p || string(o.Data) != "mount: nonsense\n" || o.mode != 0o640 || o.ino == 0 {
		t.Errorf("got %+v, %v", o, err)
	}
	// A profile without profileId is returned without being decoded.
	write(t, p, "mounts:\n  a: ro\n", 0o640)
	o, err = ReadForEdit(home, "/x")
	if err != nil || !o.Exists || string(o.Data) != "mounts:\n  a: ro\n" {
		t.Errorf("no profileId: %+v, %v", o, err)
	}
	// A missing profile, and other files in the folder never read.
	os.Remove(p)
	write(t, filepath.Join(dir, "claude.yaml"), "profileId: x\n", 0o600)
	o, err = ReadForEdit(home, "/x")
	if err != nil || o.Exists || o.Data != nil || o.Path != p {
		t.Errorf("missing: %+v, %v", o, err)
	}
	// No ~/.config at all.
	bare := t.TempDir()
	os.Chmod(bare, 0o755)
	o, err = ReadForEdit(bare, "/x")
	if err != nil || o.Exists {
		t.Errorf("no folders: %+v, %v", o, err)
	}
}

// listing returns the sorted names in dir, or nil when it doesn't exist.
func listing(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range es {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names
}

func setUmask(t *testing.T, m int) {
	t.Helper()
	old := unix.Umask(m)
	t.Cleanup(func() { unix.Umask(old) })
}

func perm(t *testing.T, p string) (os.FileMode, uint64) {
	t.Helper()
	var st unix.Stat_t
	if err := unix.Stat(p, &st); err != nil {
		t.Fatal(err)
	}
	return os.FileMode(st.Mode & 0o777), uint64(st.Nlink)
}

func TestSaveNewCreatesFolders(t *testing.T) {
	for _, umask := range []int{0o022, 0o002} {
		setUmask(t, umask)
		home := t.TempDir()
		os.Chmod(home, 0o755)
		o, err := ReadForEdit(home, "/x")
		if err != nil || o.Exists {
			t.Fatal(o, err)
		}
		if err := Save(home, o, []byte(pid+"allow: [a.com]\n")); err != nil {
			t.Fatal(err)
		}
		for _, d := range []string{filepath.Join(home, ".config"), filepath.Join(home, ".config", "masen")} {
			if m, _ := perm(t, d); m != 0o700 {
				t.Errorf("umask %o: %s mode %o", umask, d, m)
			}
		}
		p := filepath.Join(home, ".config", "masen", FileName("/x"))
		if m, n := perm(t, p); m != 0o600 || n != 1 {
			t.Errorf("umask %o: profile mode %o links %d", umask, m, n)
		}
		if got := listing(t, filepath.Dir(p)); len(got) != 1 || got[0] != FileName("/x") {
			t.Errorf("folder: %v", got)
		}
		r, err := Load(home, "/x")
		if err != nil || len(r.Profile.Allow) != 1 {
			t.Errorf("Load after Save: %+v, %v", r, err)
		}
	}
}

func TestSaveKeepsExistingFolders(t *testing.T) {
	home, dir := setup(t) // folders are 0755
	o, _ := ReadForEdit(home, "/x")
	if err := Save(home, o, []byte("env: [X]\n")); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{dir, filepath.Dir(dir)} {
		if m, _ := perm(t, d); m != 0o755 {
			t.Errorf("%s mode %o changed", d, m)
		}
	}
}

func TestSaveExistingKeepsMode(t *testing.T) {
	for _, m := range []os.FileMode{0o644, 0o640, 0o600} {
		setUmask(t, 0o077)
		home, dir := setup(t)
		p := filepath.Join(dir, FileName("/x"))
		write(t, p, "old: invalid\n", m)
		o, err := ReadForEdit(home, "/x")
		if err != nil {
			t.Fatal(err)
		}
		if err := Save(home, o, []byte("env: [X]\n")); err != nil {
			t.Fatal(err)
		}
		if got, n := perm(t, p); got != m || n != 1 {
			t.Errorf("mode %o: got %o, links %d", m, got, n)
		}
		b, _ := os.ReadFile(p)
		if string(b) != "env: [X]\n" {
			t.Errorf("content %q", b)
		}
		if got := listing(t, dir); len(got) != 1 {
			t.Errorf("left over: %v", got)
		}
	}
}

func TestSaveConflicts(t *testing.T) {
	var c *Conflict
	t.Run("changed", func(t *testing.T) {
		home, dir := setup(t)
		p := filepath.Join(dir, FileName("/x"))
		write(t, p, "env: [A]\n", 0o600)
		o, _ := ReadForEdit(home, "/x")
		write(t, p, "env: [B]\n", 0o600)
		err := Save(home, o, []byte("env: [C]\n"))
		if !errors.As(err, &c) || c.Path != p || !strings.Contains(err.Error(), p) {
			t.Fatalf("got %v", err)
		}
		if b, _ := os.ReadFile(p); string(b) != "env: [B]\n" || len(listing(t, dir)) != 1 {
			t.Errorf("wrote something: %q %v", b, listing(t, dir))
		}
	})
	t.Run("replaced", func(t *testing.T) {
		home, dir := setup(t)
		p := filepath.Join(dir, FileName("/x"))
		write(t, p, "env: [A]\n", 0o600)
		o, _ := ReadForEdit(home, "/x")
		// Same bytes, different inode (the old file is kept alive by a hardlink
		// elsewhere, so the inode number cannot be reused).
		keep := filepath.Join(home, "keep")
		os.Rename(p, keep)
		write(t, p, "env: [A]\n", 0o600)
		err := Save(home, o, []byte("env: [C]\n"))
		if !errors.As(err, &c) {
			t.Fatalf("got %v", err)
		}
		if b, _ := os.ReadFile(p); string(b) != "env: [A]\n" || len(listing(t, dir)) != 1 {
			t.Errorf("wrote something: %q", b)
		}
	})
	t.Run("deleted", func(t *testing.T) {
		home, dir := setup(t)
		p := filepath.Join(dir, FileName("/x"))
		write(t, p, "env: [A]\n", 0o600)
		o, _ := ReadForEdit(home, "/x")
		os.Remove(p)
		if err := Save(home, o, []byte("x")); !errors.As(err, &c) {
			t.Fatalf("got %v", err)
		}
		if len(listing(t, dir)) != 0 {
			t.Errorf("left over: %v", listing(t, dir))
		}
	})
	t.Run("created", func(t *testing.T) {
		home, dir := setup(t)
		p := filepath.Join(dir, FileName("/x"))
		o, _ := ReadForEdit(home, "/x")
		write(t, p, "env: [B]\n", 0o600)
		if err := Save(home, o, []byte("env: [C]\n")); !errors.As(err, &c) {
			t.Fatalf("got %v", err)
		}
		if b, _ := os.ReadFile(p); string(b) != "env: [B]\n" || len(listing(t, dir)) != 1 {
			t.Errorf("wrote something: %q", b)
		}
	})
	t.Run("created after the checks", func(t *testing.T) {
		home, dir := setup(t)
		p := filepath.Join(dir, FileName("/x"))
		o, _ := ReadForEdit(home, "/x")
		err := save(home, o, []byte("env: [C]\n"), os.Geteuid(), func() { write(t, p, "env: [B]\n", 0o600) })
		if !errors.As(err, &c) {
			t.Fatalf("got %v", err)
		}
		if b, _ := os.ReadFile(p); string(b) != "env: [B]\n" || len(listing(t, dir)) != 1 {
			t.Errorf("overwrote or left over: %q %v", b, listing(t, dir))
		}
	})
	t.Run("created after the checks, no folders of ours to remove", func(t *testing.T) {
		home := t.TempDir()
		os.Chmod(home, 0o755)
		o, _ := ReadForEdit(home, "/x")
		p := filepath.Join(home, ".config", "masen", FileName("/x"))
		err := save(home, o, []byte("x"), os.Geteuid(), func() { write(t, p, "env: [B]\n", 0o600) })
		if !errors.As(err, &c) {
			t.Fatalf("got %v", err)
		}
		// The folders were created by this call, but a profile now sits in
		// them, so Remove leaves them (and the other file) alone.
		if b, _ := os.ReadFile(p); string(b) != "env: [B]\n" {
			t.Errorf("other file touched: %q", b)
		}
	})
}

func TestSaveRefusals(t *testing.T) {
	t.Run("group-writable file", func(t *testing.T) {
		home, dir := setup(t)
		p := filepath.Join(dir, FileName("/x"))
		write(t, p, "env: [A]\n", 0o600)
		o, _ := ReadForEdit(home, "/x")
		os.Chmod(p, 0o660)
		wantRefusal(t, Save(home, o, []byte("x")), "chmod go-w "+p)
		if b, _ := os.ReadFile(p); string(b) != "env: [A]\n" || len(listing(t, dir)) != 1 {
			t.Errorf("changed: %q %v", b, listing(t, dir))
		}
	})
	t.Run("group-writable home creates nothing", func(t *testing.T) {
		home := t.TempDir()
		os.Chmod(home, 0o755)
		o, _ := ReadForEdit(home, "/x")
		os.Chmod(home, 0o775)
		wantRefusal(t, Save(home, o, []byte("x")), "writable by group or others")
		if got := listing(t, home); len(got) != 0 {
			t.Errorf("created: %v", got)
		}
	})
	t.Run("group-writable folder after creation", func(t *testing.T) {
		home, dir := setup(t)
		o, _ := ReadForEdit(home, "/x")
		os.Chmod(dir, 0o775)
		wantRefusal(t, Save(home, o, []byte("x")), "writable by group or others")
		if got := listing(t, dir); len(got) != 0 {
			t.Errorf("created: %v", got)
		}
	})
	t.Run("symlink at the path", func(t *testing.T) {
		home, dir := setup(t)
		p := filepath.Join(dir, FileName("/x"))
		o, _ := ReadForEdit(home, "/x")
		os.Symlink(filepath.Join(home, "target"), p)
		wantRefusal(t, Save(home, o, []byte("x")), "symlink")
		if got := listing(t, home); len(got) != 1 || got[0] != ".config" {
			t.Errorf("home: %v", got)
		}
	})
	t.Run("home missing", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "nohome")
		o := Original{Path: filepath.Join(home, ".config", "masen", FileName("/x"))}
		if err := Save(home, o, []byte("x")); err == nil {
			t.Error("accepted")
		}
		if _, err := os.Lstat(home); err == nil {
			t.Error("home created")
		}
	})
}

func TestSaveSymlinkAfterChecks(t *testing.T) {
	for _, existing := range []bool{true, false} {
		home, dir := setup(t)
		p := filepath.Join(dir, FileName("/x"))
		if existing {
			write(t, p, "env: [A]\n", 0o600)
		}
		o, _ := ReadForEdit(home, "/x")
		target := filepath.Join(home, "target")
		write(t, target, "precious\n", 0o600)
		err := save(home, o, []byte("env: [C]\n"), os.Geteuid(), func() {
			os.Remove(p)
			os.Symlink(target, p)
		})
		if existing {
			if err != nil {
				t.Fatal(err)
			}
			if b, _ := os.ReadFile(target); string(b) != "precious\n" {
				t.Errorf("target written through: %q", b)
			}
			if fi, _ := os.Lstat(p); fi.Mode()&os.ModeSymlink != 0 {
				t.Error("path is still a symlink")
			}
			if b, _ := os.ReadFile(p); string(b) != "env: [C]\n" {
				t.Errorf("content %q", b)
			}
		} else {
			// link refuses to replace the planted symlink.
			var c *Conflict
			if !errors.As(err, &c) {
				t.Fatalf("got %v", err)
			}
			if b, _ := os.ReadFile(target); string(b) != "precious\n" {
				t.Errorf("target written through: %q", b)
			}
		}
		if got := listing(t, dir); len(got) != 1 {
			t.Errorf("existing=%v left over: %v", existing, got)
		}
	}
}

func TestSaveFailureLeavesNothing(t *testing.T) {
	// The checks pass but the temporary file cannot be created: the folders
	// this call made are removed again.
	home := t.TempDir()
	os.Chmod(home, 0o755)
	o, _ := ReadForEdit(home, "/x")
	dir := filepath.Join(home, ".config", "masen")
	err := save(home, o, []byte("x"), os.Geteuid(), func() { os.Chmod(dir, 0o500) })
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	if err == nil {
		t.Fatal("accepted")
	}
	os.Chmod(dir, 0o700)
	// Both folders were made by this call, so both are gone again.
	if got := listing(t, filepath.Join(home, ".config")); len(got) != 0 {
		t.Errorf("left over in ~/.config: %v", got)
	}
	if got := listing(t, home); len(got) != 0 {
		t.Errorf("left over in home: %v", got)
	}
}

func TestParseProfileID(t *testing.T) {
	ok := map[string]struct {
		text, id, comment string
		line              int
	}{
		"plain":          {"profileId: abc\n", "abc", "", 1},
		"single quoted":  {"profileId: 'a b'\n", "a b", "", 1},
		"double quoted":  {"profileId: \"a: b\"\n", "a: b", "", 1},
		"comment":        {"profileId: \"x\"   # my label\n", "x", "# my label", 1},
		"after comments": {"# c\n\nmounts:\n  a: ro\nprofileId: x\nallow: [h.com]\n", "x", "", 5},
		"last, no eol":   {"allow: [h.com]\nprofileId: x", "x", "", 2},
		"number":         {"profileId: 42\n", "42", "", 1},
		"escapes":        {"profileId: \"a\\nb\"\n", "a\nb", "", 1},
	}
	for name, c := range ok {
		p, err := Parse([]byte(c.text))
		if err != nil || p.ID != c.id || p.IDLine != c.line || p.IDComment != c.comment {
			t.Errorf("%s: %+v, %v", name, p, err)
		}
	}
	for name, c := range map[string]string{
		"missing": "mounts: {}\n", "null": "profileId:\n", "tilde": "profileId: ~\n", "empty": "profileId: \"\"\n", "comment only": "# x\n",
	} {
		if _, err := Parse([]byte(c)); !errors.Is(err, ErrNoProfileID) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, c := range map[string]string{
		"literal":         "profileId: |\n  abc\nmounts: {}\n",
		"folded":          "profileId: >\n  abc\n",
		"plain continued": "profileId: abc\n  def\n",
		"quoted broken":   "profileId: \"abc\n  def\"\n",
		"value next line": "profileId:\n  abc\n",
		"inline":          "{profileId: x, mounts: {a: ro}}\n",
		"inline later":    "mounts: {a: ro}\nprofileId: x\n---\n",
	} {
		_, err := Parse([]byte(c))
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		if name != "inline later" && !strings.Contains(err.Error(), `profileId must be on one line, e.g. profileId: "/home/you/src/x"`) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLoadNoProfileID(t *testing.T) {
	home, dir := setup(t)
	p := filepath.Join(dir, FileName("/x y"))
	write(t, p, "allow: [a.com]\n", 0o600)
	_, err := Load(home, "/x y")
	wantRefusal(t, err, p, `add profileId: "/x y" to `+p)
}
