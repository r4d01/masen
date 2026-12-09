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
		if _, err := Parse([]byte(c)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	p, err := Parse([]byte("mounts:\n  b: rw\n  a: ro\nallow: [a.com]\nenv: [X]\n"))
	if err != nil || len(p.Mounts) != 2 || p.Mounts[0].Path != "b" {
		t.Errorf("got %+v, %v", p, err)
	}
	if _, err := Parse(nil); err != nil {
		t.Errorf("empty: %v", err)
	}
	_, err = Parse([]byte("# " + strings.Repeat("x", maxSize-1)))
	if err == nil || !strings.Contains(err.Error(), "larger than 1048576 bytes") || !strings.Contains(err.Error(), "shorten the profile to 1 MiB or less") {
		t.Errorf("over 1 MiB: %v", err)
	}
	if _, err := Parse([]byte("# " + strings.Repeat("x", maxSize-2))); err != nil {
		t.Errorf("exactly 1 MiB: %v", err)
	}
}

func TestReadForEditRefusals(t *testing.T) {
	home, dir := setup(t)
	p := filepath.Join(dir, "a.yaml")
	uid := os.Geteuid()

	os.Symlink(filepath.Join(home, "real.yaml"), p)
	_, err := ReadForEdit(home, "a", "/x")
	wantRefusal(t, err, p, "symlink")
	os.Remove(p)

	os.Mkdir(p, 0o755)
	_, err = ReadForEdit(home, "a", "/x")
	wantRefusal(t, err, p, "regular file")
	os.Remove(p)

	write(t, p, "", 0o600)
	os.Link(p, filepath.Join(home, "other"))
	_, err = ReadForEdit(home, "a", "/x")
	wantRefusal(t, err, "remove the extra hardlink")
	os.Remove(filepath.Join(home, "other"))

	write(t, p, "", 0o664)
	_, err = ReadForEdit(home, "a", "/x")
	wantRefusal(t, err, "chmod go-w "+p)
	write(t, p, "", 0o600)

	_, err = readForEdit(home, "a", "/x", uid+1)
	wantRefusal(t, err, "chown $USER", dir)
	if err := checkFile(&unix.Stat_t{Mode: unix.S_IFREG, Nlink: 1}, p, uid+1); err == nil {
		t.Error("owner not checked")
	}

	write(t, p, "# "+strings.Repeat("x", maxSize-1), 0o600)
	_, err = ReadForEdit(home, "a", "/x")
	wantRefusal(t, err, "larger than 1048576 bytes")
	os.Remove(p)

	if err := os.Chmod(dir, 0o775); err != nil {
		t.Fatal(err)
	}
	_, err = ReadForEdit(home, "a", "/x")
	wantRefusal(t, err, "writable by group or others")
	os.Chmod(dir, 0o755)

	if _, err = ReadForEdit(home, "bad/name", "/x"); err == nil {
		t.Error("bad name accepted")
	}
}

func TestReadForEditFIFO(t *testing.T) {
	home, dir := setup(t)
	p := filepath.Join(dir, "a.yaml")
	if err := unix.Mkfifo(p, 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := ReadForEdit(home, "a", "/x"); done <- err }()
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
	p := filepath.Join(dir, "a.yaml")
	write(t, p, "mount: nonsense\n", 0o640)
	o, err := ReadForEdit(home, "a", "/x")
	if err != nil || !o.Exists || o.Path != p || string(o.Data) != "mount: nonsense\n" || o.mode != 0o640 || o.ino == 0 {
		t.Errorf("got %+v, %v", o, err)
	}
	// Missing named and default profiles.
	o, err = ReadForEdit(home, "nope", "/x")
	if err != nil || o.Exists || o.Data != nil || o.Path != filepath.Join(dir, "nope.yaml") {
		t.Errorf("named: %+v, %v", o, err)
	}
	o, err = ReadForEdit(home, "", "/x")
	if err != nil || o.Exists || o.Path != filepath.Join(dir, DefaultName("/x")+".yaml") {
		t.Errorf("default: %+v, %v", o, err)
	}
	// No ~/.config at all.
	bare := t.TempDir()
	os.Chmod(bare, 0o755)
	o, err = ReadForEdit(bare, "n", "/x")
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
		o, err := ReadForEdit(home, "a", "/x")
		if err != nil || o.Exists {
			t.Fatal(o, err)
		}
		if err := Save(home, o, []byte("allow: [a.com]\n")); err != nil {
			t.Fatal(err)
		}
		for _, d := range []string{filepath.Join(home, ".config"), filepath.Join(home, ".config", "masen")} {
			if m, _ := perm(t, d); m != 0o700 {
				t.Errorf("umask %o: %s mode %o", umask, d, m)
			}
		}
		p := filepath.Join(home, ".config", "masen", "a.yaml")
		if m, n := perm(t, p); m != 0o600 || n != 1 {
			t.Errorf("umask %o: profile mode %o links %d", umask, m, n)
		}
		if got := listing(t, filepath.Dir(p)); len(got) != 1 || got[0] != "a.yaml" {
			t.Errorf("folder: %v", got)
		}
		r, err := Load(home, "a", "/x")
		if err != nil || len(r.Profile.Allow) != 1 {
			t.Errorf("Load after Save: %+v, %v", r, err)
		}
	}
}

func TestSaveKeepsExistingFolders(t *testing.T) {
	home, dir := setup(t) // folders are 0755
	o, _ := ReadForEdit(home, "a", "/x")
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
		p := filepath.Join(dir, "a.yaml")
		write(t, p, "old: invalid\n", m)
		o, err := ReadForEdit(home, "a", "/x")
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
		p := filepath.Join(dir, "a.yaml")
		write(t, p, "env: [A]\n", 0o600)
		o, _ := ReadForEdit(home, "a", "/x")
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
		p := filepath.Join(dir, "a.yaml")
		write(t, p, "env: [A]\n", 0o600)
		o, _ := ReadForEdit(home, "a", "/x")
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
		p := filepath.Join(dir, "a.yaml")
		write(t, p, "env: [A]\n", 0o600)
		o, _ := ReadForEdit(home, "a", "/x")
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
		p := filepath.Join(dir, "a.yaml")
		o, _ := ReadForEdit(home, "a", "/x")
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
		p := filepath.Join(dir, "a.yaml")
		o, _ := ReadForEdit(home, "a", "/x")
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
		o, _ := ReadForEdit(home, "a", "/x")
		p := filepath.Join(home, ".config", "masen", "a.yaml")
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
		p := filepath.Join(dir, "a.yaml")
		write(t, p, "env: [A]\n", 0o600)
		o, _ := ReadForEdit(home, "a", "/x")
		os.Chmod(p, 0o660)
		wantRefusal(t, Save(home, o, []byte("x")), "chmod go-w "+p)
		if b, _ := os.ReadFile(p); string(b) != "env: [A]\n" || len(listing(t, dir)) != 1 {
			t.Errorf("changed: %q %v", b, listing(t, dir))
		}
	})
	t.Run("group-writable home creates nothing", func(t *testing.T) {
		home := t.TempDir()
		os.Chmod(home, 0o755)
		o, _ := ReadForEdit(home, "a", "/x")
		os.Chmod(home, 0o775)
		wantRefusal(t, Save(home, o, []byte("x")), "writable by group or others")
		if got := listing(t, home); len(got) != 0 {
			t.Errorf("created: %v", got)
		}
	})
	t.Run("group-writable folder after creation", func(t *testing.T) {
		home, dir := setup(t)
		o, _ := ReadForEdit(home, "a", "/x")
		os.Chmod(dir, 0o775)
		wantRefusal(t, Save(home, o, []byte("x")), "writable by group or others")
		if got := listing(t, dir); len(got) != 0 {
			t.Errorf("created: %v", got)
		}
	})
	t.Run("symlink at the path", func(t *testing.T) {
		home, dir := setup(t)
		p := filepath.Join(dir, "a.yaml")
		o, _ := ReadForEdit(home, "a", "/x")
		os.Symlink(filepath.Join(home, "target"), p)
		wantRefusal(t, Save(home, o, []byte("x")), "symlink")
		if got := listing(t, home); len(got) != 1 || got[0] != ".config" {
			t.Errorf("home: %v", got)
		}
	})
	t.Run("home missing", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "nohome")
		o := Original{Path: filepath.Join(home, ".config", "masen", "a.yaml")}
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
		p := filepath.Join(dir, "a.yaml")
		if existing {
			write(t, p, "env: [A]\n", 0o600)
		}
		o, _ := ReadForEdit(home, "a", "/x")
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
	o, _ := ReadForEdit(home, "a", "/x")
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
