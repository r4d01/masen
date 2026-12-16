package profile

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/r4d01/masen/internal/spec"
	"golang.org/x/sys/unix"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// setup returns a home with a 0755 ~/.config/masen folder.
func setup(t *testing.T) (home, dir string) {
	t.Helper()
	home = t.TempDir()
	if err := os.Chmod(home, 0o755); err != nil {
		t.Fatal(err)
	}
	dir = filepath.Join(home, ".config", "masen")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return
}

func write(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func wantRefusal(t *testing.T, err error, contains ...string) {
	t.Helper()
	var r *Refusal
	if !errors.As(err, &r) {
		t.Fatalf("want *Refusal, got %v", err)
	}
	for _, c := range contains {
		if !strings.Contains(err.Error(), c) {
			t.Errorf("error %q lacks %q", err, c)
		}
	}
}

func TestLocation(t *testing.T) {
	if _, err := Dir("relative/home"); err == nil {
		t.Error("relative HOME accepted")
	}
	if _, err := Dir(""); err == nil {
		t.Error("empty HOME accepted")
	}
	d, _ := Dir("/home/u/")
	if d != "/home/u/.config/masen" {
		t.Errorf("Dir = %q", d)
	}
	sum := sha256.Sum256([]byte("/work/proj"))
	want := "project-" + hex.EncodeToString(sum[:])[:32] + ".yaml"
	if got := FileName("/work/proj"); got != want || len(got) != len("project-")+32+len(".yaml") {
		t.Errorf("FileName = %q, want %q", got, want)
	}
	if FileName("/a") == FileName("/b") {
		t.Error("collision")
	}
	p, err := Path("/home/u", "/work/proj")
	if err != nil || p != "/home/u/.config/masen/"+want {
		t.Errorf("Path = %q, %v", p, err)
	}
	if _, err := Path("rel", "/work/proj"); err == nil {
		t.Error("relative HOME accepted")
	}
}

func TestLoadMissing(t *testing.T) {
	home, dir := setup(t)
	r, err := Load(home, "/work/proj")
	if err != nil || r.Found {
		t.Fatalf("got %+v, %v", r, err)
	}
	if r.Path != filepath.Join(dir, FileName("/work/proj")) {
		t.Errorf("path %q", r.Path)
	}
	// Also with no profile folder at all.
	home2 := t.TempDir()
	os.Chmod(home2, 0o755)
	if r, err := Load(home2, "/x"); err != nil || r.Found {
		t.Fatalf("got %+v, %v", r, err)
	}
}

func TestLoadOK(t *testing.T) {
	home, dir := setup(t)
	write(t, filepath.Join(dir, FileName("/x")), `
mounts:
  ~/go/pkg/mod: ro
  .env: hide
  ~/.cache: overlay
  out:
  ~/w: rw
  /dev/ttyACM0: dev
allow:
  - github.com
  - "github.com:22"
  - "[::1]:8080"
  - 10.0.0.1
  - "10.0.0.1:81"
  - example.com.
env: [GOFLAGS, _X1]
`, 0o640)
	r, err := Load(home, "/x")
	if err != nil || !r.Found {
		t.Fatal(r, err)
	}
	want := Mounts{{"~/go/pkg/mod", "ro"}, {".env", "hide"}, {"~/.cache", "overlay"}, {"out", "ro"}, {"~/w", "rw"}, {"/dev/ttyACM0", "dev"}}
	if len(r.Profile.Mounts) != len(want) {
		t.Fatalf("mounts %v", r.Profile.Mounts)
	}
	for i := range want {
		if r.Profile.Mounts[i] != want[i] {
			t.Errorf("mount %d = %v, want %v", i, r.Profile.Mounts[i], want[i])
		}
	}
	if len(r.Profile.Allow) != 6 || len(r.Profile.Env) != 2 {
		t.Errorf("%+v", r.Profile)
	}
}

func TestLoadDefaultProfileFound(t *testing.T) {
	home, dir := setup(t)
	write(t, filepath.Join(dir, FileName("/w")), "allow: [a.com]\n", 0o600)
	r, err := Load(home, "/w")
	if err != nil || !r.Found || len(r.Profile.Allow) != 1 {
		t.Fatal(r, err)
	}
}

func TestEmptyProfiles(t *testing.T) {
	home, dir := setup(t)
	for _, c := range []string{"", "# only a comment\n", "mounts:\nallow:\nenv:\n"} {
		write(t, filepath.Join(dir, FileName("/x")), c, 0o600)
		r, err := Load(home, "/x")
		if err != nil || !r.Found || len(r.Profile.Mounts)+len(r.Profile.Allow)+len(r.Profile.Env) != 0 {
			t.Errorf("%q: %+v, %v", c, r, err)
		}
	}
}

func TestFileChecks(t *testing.T) {
	home, dir := setup(t)
	p := filepath.Join(dir, FileName("/x"))

	// Symlink.
	write(t, filepath.Join(home, "real.yaml"), "", 0o600)
	os.Symlink(filepath.Join(home, "real.yaml"), p)
	_, err := Load(home, "/x")
	wantRefusal(t, err, p, "symlink", "replace the symlink with a regular file")
	os.Remove(p)

	// Dangling symlink is refused too, not treated as missing.
	os.Symlink(filepath.Join(home, "gone.yaml"), p)
	_, err = Load(home, "/x")
	wantRefusal(t, err, "symlink")
	os.Remove(p)

	// Not a regular file.
	os.Mkdir(p, 0o755)
	_, err = Load(home, "/x")
	wantRefusal(t, err, p, "regular file")
	os.Remove(p)

	// Hardlink.
	write(t, p, "", 0o600)
	os.Link(p, filepath.Join(home, "other"))
	_, err = Load(home, "/x")
	wantRefusal(t, err, p, "remove the extra hardlink")
	os.Remove(filepath.Join(home, "other"))

	// Modes.
	for _, m := range []os.FileMode{0o620, 0o602, 0o666, 0o664} {
		write(t, p, "", m)
		_, err = Load(home, "/x")
		wantRefusal(t, err, "chmod go-w "+p)
	}
	for _, m := range []os.FileMode{0o600, 0o640, 0o644, 0o700, 0o755, 0o400} {
		write(t, p, "", m)
		if _, err = Load(home, "/x"); err != nil {
			t.Errorf("mode %o refused: %v", m, err)
		}
	}

	// Owner, through the injectable uid.
	var st unix.Stat_t
	if err := unix.Stat(p, &st); err != nil {
		t.Fatal(err)
	}
	wantRefusal(t, checkFile(&st, p, os.Geteuid()+1), "chown $USER", p)
}

// TestSpecialFilesNotOpened checks that a FIFO (with no writer), a socket and a
// folder at the profile path are refused without hanging.
func TestSpecialFilesNotOpened(t *testing.T) {
	mk := map[string]func(t *testing.T, p string){
		"fifo": func(t *testing.T, p string) {
			if err := unix.Mkfifo(p, 0o644); err != nil {
				t.Fatal(err)
			}
		},
		"socket": func(t *testing.T, p string) {
			// sun_path is short: bind through a relative path in the folder.
			wd, _ := os.Getwd()
			defer os.Chdir(wd)
			if err := os.Chdir(filepath.Dir(p)); err != nil {
				t.Fatal(err)
			}
			l, err := net.Listen("unix", filepath.Base(p))
			if err != nil {
				t.Fatal(err)
			}
			l.(*net.UnixListener).SetUnlinkOnClose(false)
			t.Cleanup(func() { l.Close() })
		},
		"folder": func(t *testing.T, p string) {
			if err := os.Mkdir(p, 0o755); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, f := range mk {
		t.Run(name, func(t *testing.T) {
			home, dir := setup(t)
			p := filepath.Join(dir, FileName("/x"))
			f(t, p)
			done := make(chan error, 1)
			go func() { _, err := Load(home, "/x"); done <- err }()
			select {
			case err := <-done:
				wantRefusal(t, err, p, "the profile is not a regular file", "replace it with a regular file")
			case <-time.After(5 * time.Second):
				t.Fatal("Load did not return: the profile was opened")
			}
		})
	}
}

func TestReadCheckedResult(t *testing.T) {
	home, dir := setup(t)
	p := filepath.Join(dir, FileName("/x"))
	c, err := readChecked(home, p, os.Geteuid())
	if err != nil || c.exists {
		t.Fatalf("missing: %+v, %v", c, err)
	}
	write(t, p, "mounts: {}\n", 0o600)
	var st unix.Stat_t
	if err := unix.Stat(p, &st); err != nil {
		t.Fatal(err)
	}
	c, err = readChecked(home, p, os.Geteuid())
	if err != nil || !c.exists || string(c.data) != "mounts: {}\n" || c.dev != uint64(st.Dev) || c.ino != uint64(st.Ino) {
		t.Fatalf("got %+v, %v", c, err)
	}
}

func TestFolderChecks(t *testing.T) {
	home, dir := setup(t)
	write(t, filepath.Join(dir, FileName("/x")), "", 0o600)
	cfg := filepath.Dir(dir)
	for _, d := range []string{dir, cfg, home} {
		if err := os.Chmod(d, 0o775); err != nil {
			t.Fatal(err)
		}
		_, err := Load(home, "/x")
		wantRefusal(t, err, d, "chmod go-w "+d)
		os.Chmod(d, 0o700)
		if _, err := Load(home, "/x"); err != nil {
			t.Errorf("0700 %s refused: %v", d, err)
		}
		os.Chmod(d, 0o755)
	}
	// Owner of a folder.
	_, err := load(home, "/x", os.Geteuid()+1)
	wantRefusal(t, err, "chown $USER")
	// Missing folders are skipped.
	os.RemoveAll(cfg)
	if _, err := Load(home, "/x"); err != nil {
		t.Error(err)
	}
	// Only up to $HOME: a bad parent of home is ignored.
	parent := filepath.Dir(home)
	if st, err := os.Stat(parent); err == nil && st.Mode().Perm()&0o022 != 0 {
		if _, err := Load(home, "/x"); err != nil {
			t.Error(err)
		}
	}
}

func TestDecodeErrors(t *testing.T) {
	home, dir := setup(t)
	cases := map[string]string{
		"unknown field":   "mount: {}\n",
		"duplicate mount": "mounts:\n  a: ro\n  a: rw\n",
		"duplicate key":   "allow: [a.com]\nallow: [b.com]\n",
		"two documents":   "allow: [a.com]\n---\nallow: [b.com]\n",
		"empty second":    "allow: [a.com]\n---\n",
		"bad mode":        "mounts:\n  a: rwx\n",
		"mode case":       "mounts:\n  a: RO\n",
		"mode case dev":   "mounts:\n  a: Dev\n",
		"mode not scalar": "mounts:\n  a: [ro]\n",
		"mounts a list":   "mounts: [a]\n",
		"empty path":      "mounts:\n  \"\": ro\n",
		"non-string key":  "mounts:\n  1: ro\n",
		"bad allow":       "allow: ['a b']\n",
		"allow empty":     "allow: ['']\n",
		"allow port 0":    "allow: ['a.com:0']\n",
		"allow port big":  "allow: ['a.com:65536']\n",
		"allow no port":   "allow: ['a.com:']\n",
		"allow slash":     "allow: ['a.com/x']\n",
		"allow url":       "allow: ['https://a.com']\n",
		"allow bracket":   "allow: ['[a.com]:80']\n",
		"allow v4 in []":  "allow: ['[1.2.3.4]']\n",
		"allow wildcard":  "allow: ['*.a.com']\n",
		"allow zone":      "allow: ['fe80::1%eth0']\n",
		"env bad":         "env: ['A-B']\n",
		"env digit":       "env: ['1A']\n",
		"env empty":       "env: ['']\n",
		"env equals":      "env: ['A=b']\n",
		"not a mapping":   "- a\n",
		"syntax":          "allow: [\n",
	}
	for name, c := range cases {
		write(t, filepath.Join(dir, FileName("/x")), c, 0o600)
		_, err := Load(home, "/x")
		if err == nil {
			t.Errorf("%s: accepted", name)
		} else if !strings.Contains(err.Error(), filepath.Join(dir, FileName("/x"))) {
			t.Errorf("%s: error lacks path: %v", name, err)
		}
	}
}

func TestTooLarge(t *testing.T) {
	home, dir := setup(t)
	path := filepath.Join(dir, FileName("/x"))
	write(t, path, "# "+strings.Repeat("x", maxSize-2), 0o600)
	if _, err := Load(home, "/x"); err != nil {
		t.Errorf("profile of exactly 1 MiB refused: %v", err)
	}
	write(t, path, "# "+strings.Repeat("x", maxSize-1), 0o600)
	_, err := Load(home, "/x")
	var r *Refusal
	if !errors.As(err, &r) {
		t.Fatalf("want *Refusal, got %v", err)
	}
	if r.Path != path || r.Problem != "the profile is larger than 1048576 bytes" || r.Fix != "shorten the profile to 1 MiB or less" {
		t.Errorf("refusal = %+v", *r)
	}
	want := path + ": the profile is larger than 1048576 bytes. Fix: shorten the profile to 1 MiB or less"
	if err.Error() != want {
		t.Errorf("message %q, want %q", err, want)
	}
}

func TestAllowValid(t *testing.T) {
	for _, a := range []string{"a", "a.com", "A.COM", "a-b.c_d.com", "a.com.", "a.com:443", "1.2.3.4", "1.2.3.4:80", "[::1]", "[::1]:8080", "localhost:3000", "xn--e1afmkfd.com"} {
		if err := validAllow(a); err != nil {
			t.Errorf("%q: %v", a, err)
		}
	}
}

func TestAllowBareIPv6(t *testing.T) {
	for _, a := range []string{"::1", "2001:db8::1", "::ffff:1.2.3.4", "fe80::1%eth0"} {
		err := validAllow(a)
		if err == nil || !strings.Contains(err.Error(), "brackets") {
			t.Errorf("%q: want a brackets error, got %v", a, err)
		}
	}
	home, dir := setup(t)
	write(t, filepath.Join(dir, FileName("/x")), "allow: ['::1']\n", 0o600)
	_, err := Load(home, "/x")
	if err == nil || !strings.Contains(err.Error(), filepath.Join(dir, FileName("/x"))) || !strings.Contains(err.Error(), "brackets") {
		t.Errorf("Load: want an error naming the path and brackets, got %v", err)
	}
}

func TestAllowZone(t *testing.T) {
	for _, a := range []string{"[fe80::1%eth0]", "[fe80::1%eth0]:443"} {
		err := validAllow(a)
		if err == nil || !strings.Contains(err.Error(), "zones") {
			t.Errorf("%q: want a zones error, got %v", a, err)
		}
	}
	home, dir := setup(t)
	write(t, filepath.Join(dir, FileName("/x")), "allow: ['[fe80::1%eth0]']\n", 0o600)
	_, err := Load(home, "/x")
	if err == nil || !strings.Contains(err.Error(), filepath.Join(dir, FileName("/x"))) || !strings.Contains(err.Error(), "zones") {
		t.Errorf("Load: want an error naming the path and zones, got %v", err)
	}
}

func TestAllowAgreesWithSpec(t *testing.T) {
	for _, a := range []string{
		"::1", "2001:db8::1", "::ffff:1.2.3.4", "::1:80", "2001:db8::1:8080",
		"[::1]", "[::1]:8080", "[2001:db8::1]:443", "[::ffff:1.2.3.4]", "[::1", "[::1]x", "[::1]:", "[fe80::1%eth0]", "[fe80::1%eth0]:443", "[1.2.3.4]",
		"1.2.3.4", "1.2.3.4:80", "1.2.3.4:", "a", "a.com", "A.COM", "a.com:443", "a.com:", "a.com:0", "a.com:65536", "a b", "",
		"localhost:3000", "a.com/x",
	} {
		_, specErr := spec.ParseAllow(a)
		if got := validAllow(a); (got == nil) != (specErr == nil) {
			t.Errorf("%q: profile err=%v, spec err=%v", a, got, specErr)
		}
	}
}

func TestOverlap(t *testing.T) {
	home, dir := setup(t)
	other := t.TempDir()
	rw := []string{other}

	// No overlap.
	if err := CheckOverlap(home, other, rw); err != nil {
		t.Fatal(err)
	}
	// Sibling with a common name prefix is no overlap.
	sib := filepath.Join(home, ".config", "masen2")
	os.Mkdir(sib, 0o755)
	if err := CheckOverlap(home, sib, []string{sib}); err != nil {
		t.Errorf("masen2 treated as overlap: %v", err)
	}

	for _, existing := range []bool{true, false} {
		if !existing {
			os.RemoveAll(dir)
		}
		cases := map[string]struct {
			cwd string
			rw  []string
		}{
			"cwd is home":        {home, nil},
			"cwd is .config":     {filepath.Dir(dir), nil},
			"cwd is folder":      {dir, nil},
			"cwd inside folder":  {filepath.Join(dir, "sub", "deeper"), nil},
			"rw is home":         {other, []string{home}},
			"rw is .config":      {other, []string{filepath.Dir(dir)}},
			"rw is folder":       {other, []string{dir}},
			"rw inside folder":   {other, []string{filepath.Join(dir, "x")}},
			"rw spelled with ..": {other, []string{filepath.Join(home, "x", "..", ".config")}},
			"rw is /":            {other, []string{"/"}},
		}
		for name, c := range cases {
			err := CheckOverlap(home, c.cwd, c.rw)
			if err == nil {
				t.Errorf("existing=%v %s: no refusal", existing, name)
				continue
			}
			wantRefusal(t, err, "overlaps the profile folder")
			if len(c.rw) > 0 && !strings.Contains(err.Error(), "mount ~/.config ro or overlay instead of rw") {
				t.Errorf("%s: no fix: %v", name, err)
			}
		}
	}
	if err := CheckOverlap(home, "relative", nil); err == nil {
		t.Error("relative cwd accepted")
	}
}

func TestOverlapSymlinks(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	proj := filepath.Join(root, "proj")
	os.MkdirAll(home, 0o755)
	os.MkdirAll(filepath.Join(proj, "cfg", "masen"), 0o755)

	// ~/.config symlinked into the project.
	os.Symlink(filepath.Join(proj, "cfg"), filepath.Join(home, ".config"))
	err := CheckOverlap(home, proj, nil)
	wantRefusal(t, err, "overlaps")
	err = CheckOverlap(home, root+"/elsewhere", []string{filepath.Join(proj, "cfg")})
	wantRefusal(t, err, "overlaps")
	if err := CheckOverlap(home, root+"/elsewhere", nil); err != nil {
		t.Error(err)
	}
	os.Remove(filepath.Join(home, ".config"))

	// ~/.config/masen symlinked into the project (target missing).
	os.MkdirAll(filepath.Join(home, ".config"), 0o755)
	os.Symlink(filepath.Join(proj, "later"), filepath.Join(home, ".config", "masen"))
	wantRefusal(t, CheckOverlap(home, proj, nil), "overlaps")
	// A relative dangling symlink.
	os.Remove(filepath.Join(home, ".config", "masen"))
	os.Symlink("../../proj/later/x", filepath.Join(home, ".config", "masen"))
	wantRefusal(t, CheckOverlap(home, proj, nil), "overlaps")
	os.Remove(filepath.Join(home, ".config", "masen"))

	// A symlinked cwd resolves to the real location.
	os.Symlink(home, filepath.Join(root, "homelink"))
	wantRefusal(t, CheckOverlap(home, filepath.Join(root, "homelink"), nil), "overlaps")

	// Symlink loop.
	os.Symlink(filepath.Join(home, ".config", "masen"), filepath.Join(home, ".config", "masen"))
	if err := CheckOverlap(home, proj, nil); err == nil {
		t.Error("loop accepted")
	}
}

func TestRefusalMessage(t *testing.T) {
	e := &Refusal{"/p", "bad", "do x"}
	if e.Error() != "/p: bad. Fix: do x" {
		t.Error(e.Error())
	}
}

func TestPortsDecode(t *testing.T) {
	for _, text := range []string{
		"ports: [\"3000\", \"8080:3000\"]\n",
		"ports:\n  - 3000\n  - 8080:3000\n",
	} {
		p, err := Parse([]byte(text))
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		if len(p.Ports) != 2 || p.Ports[0] != "3000" || p.Ports[1] != "8080:3000" {
			t.Errorf("%q: ports %q", text, p.Ports)
		}
	}
	for _, text := range []string{"ports: {a: b}\n", "ports: [[3000]]\n", "ports: 3000\n", "ports: [{a: b}]\n"} {
		if _, err := Parse([]byte(text)); err == nil {
			t.Errorf("%q decoded", text)
		}
	}
}

func TestClaudeSection(t *testing.T) {
	for text, want := range map[string]bool{
		"claude: {ide: true}\n":  true,
		"claude:\n  ide: true\n": true,
		"claude: {ide: false}\n": false,
		"allow: [a.com]\n":       false,
		"claude:\n":              false,
		"claude:\n  ide:\n":      false,
	} {
		p, err := Parse([]byte(text))
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		if bool(p.Claude.IDE) != want {
			t.Errorf("%q: ide %v, want %v", text, p.Claude.IDE, want)
		}
	}
	_, err := Parse([]byte("allow: [a.com]\nclaude: {idx: true}\n"))
	if err == nil || !strings.Contains(err.Error(), "line 2") || !strings.Contains(err.Error(), "idx") {
		t.Errorf("unknown field: %v", err)
	}
	for _, v := range []string{"yes", "on", "True", `"true"`, "1", "[true]", "'false'", "TRUE"} {
		_, err := Parse([]byte("claude:\n  ide: " + v + "\n"))
		if err == nil || !strings.Contains(err.Error(), "line 2: claude: ide must be true or false") {
			t.Errorf("ide: %s: %v", v, err)
		}
	}
	if _, err := Parse([]byte("claude: true\n")); err == nil {
		t.Error("claude: true accepted")
	}
}
