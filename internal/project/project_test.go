package project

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

// setup returns a home directory with a 0755 ~/.config/masen directory.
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
	r, err := Load(home, "/work/proj", Host{})
	if err != nil || r.Found {
		t.Fatalf("got %+v, %v", r, err)
	}
	if r.Path != filepath.Join(dir, FileName("/work/proj")) {
		t.Errorf("path %q", r.Path)
	}
	// Also test with no config directory.
	home2 := t.TempDir()
	os.Chmod(home2, 0o755)
	if r, err := Load(home2, "/x", Host{}); err != nil || r.Found {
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
	r, err := Load(home, "/x", Host{})
	if err != nil || !r.Found {
		t.Fatal(r, err)
	}
	want := Mounts{
		{Path: "~/go/pkg/mod", Mode: "ro"}, {Path: ".env", Mode: "hide"}, {Path: "~/.cache", Mode: "overlay"},
		{Path: "out", Mode: "ro"}, {Path: "~/w", Mode: "rw"}, {Path: "/dev/ttyACM0", Mode: "dev"},
	}
	if len(r.File.Mounts) != len(want) {
		t.Fatalf("mounts %v", r.File.Mounts)
	}
	for i := range want {
		if r.File.Mounts[i] != want[i] {
			t.Errorf("mount %d = %v, want %v", i, r.File.Mounts[i], want[i])
		}
	}
	if len(r.File.Allow) != 6 || len(r.File.Env) != 2 {
		t.Errorf("%+v", r.File)
	}
}

func TestLoadDefaultProjectFound(t *testing.T) {
	home, dir := setup(t)
	write(t, filepath.Join(dir, FileName("/w")), "allow: [a.com]\n", 0o600)
	r, err := Load(home, "/w", Host{})
	if err != nil || !r.Found || len(r.File.Allow) != 1 {
		t.Fatal(r, err)
	}
}

func TestEmptyProjects(t *testing.T) {
	home, dir := setup(t)
	for _, c := range []string{"", "# only a comment\n", "mounts:\nallow:\nenv:\n"} {
		write(t, filepath.Join(dir, FileName("/x")), c, 0o600)
		r, err := Load(home, "/x", Host{})
		if err != nil || !r.Found || len(r.File.Mounts)+len(r.File.Allow)+len(r.File.Env) != 0 {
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
	_, err := Load(home, "/x", Host{})
	wantRefusal(t, err, p, "symlink", "replace the symlink with a regular file")
	os.Remove(p)

	// A dangling symlink is also refused, and is not treated as missing.
	os.Symlink(filepath.Join(home, "gone.yaml"), p)
	_, err = Load(home, "/x", Host{})
	wantRefusal(t, err, "symlink")
	os.Remove(p)

	// Not a regular file.
	os.Mkdir(p, 0o755)
	_, err = Load(home, "/x", Host{})
	wantRefusal(t, err, p, "regular file")
	os.Remove(p)

	// Hardlink.
	write(t, p, "", 0o600)
	os.Link(p, filepath.Join(home, "other"))
	_, err = Load(home, "/x", Host{})
	wantRefusal(t, err, p, "remove the extra hardlink")
	os.Remove(filepath.Join(home, "other"))

	// Modes.
	for _, m := range []os.FileMode{0o620, 0o602, 0o666, 0o664} {
		write(t, p, "", m)
		_, err = Load(home, "/x", Host{})
		wantRefusal(t, err, "chmod go-w "+p)
	}
	for _, m := range []os.FileMode{0o600, 0o640, 0o644, 0o700, 0o755, 0o400} {
		write(t, p, "", m)
		if _, err = Load(home, "/x", Host{}); err != nil {
			t.Errorf("mode %o refused: %v", m, err)
		}
	}

	// Owner, through the uid that tests can replace.
	var st unix.Stat_t
	if err := unix.Stat(p, &st); err != nil {
		t.Fatal(err)
	}
	wantRefusal(t, checkFile(&st, p, os.Geteuid()+1), "chown $USER", p)
}

// TestSpecialFilesNotOpened checks that Load refuses a FIFO (with no writer), a
// socket and a directory at the project file path, and does not hang.
func TestSpecialFilesNotOpened(t *testing.T) {
	mk := map[string]func(t *testing.T, p string){
		"fifo": func(t *testing.T, p string) {
			if err := unix.Mkfifo(p, 0o644); err != nil {
				t.Fatal(err)
			}
		},
		"socket": func(t *testing.T, p string) {
			// sun_path is short, so bind through a relative path in the directory.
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
		"directory": func(t *testing.T, p string) {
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
			go func() { _, err := Load(home, "/x", Host{}); done <- err }()
			select {
			case err := <-done:
				wantRefusal(t, err, p, "the project file is not a regular file", "replace it with a regular file")
			case <-time.After(5 * time.Second):
				t.Fatal("Load did not return: the project file was opened")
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

func TestDirChecks(t *testing.T) {
	home, dir := setup(t)
	write(t, filepath.Join(dir, FileName("/x")), "", 0o600)
	cfg := filepath.Dir(dir)
	for _, d := range []string{dir, cfg, home} {
		if err := os.Chmod(d, 0o775); err != nil {
			t.Fatal(err)
		}
		_, err := Load(home, "/x", Host{})
		wantRefusal(t, err, d, "chmod go-w "+d)
		os.Chmod(d, 0o700)
		if _, err := Load(home, "/x", Host{}); err != nil {
			t.Errorf("0700 %s refused: %v", d, err)
		}
		os.Chmod(d, 0o755)
	}
	// Owner of a directory.
	_, err := load(home, "/x", os.Geteuid()+1, Host{})
	wantRefusal(t, err, "chown $USER")
	// Missing directories are skipped.
	os.RemoveAll(cfg)
	if _, err := Load(home, "/x", Host{}); err != nil {
		t.Error(err)
	}
	// Only the directories up to $HOME are checked. A bad parent of home is ignored.
	parent := filepath.Dir(home)
	if st, err := os.Stat(parent); err == nil && st.Mode().Perm()&0o022 != 0 {
		if _, err := Load(home, "/x", Host{}); err != nil {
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
		"not a mapping":   "- a\n",
		"syntax":          "allow: [\n",
	}
	for name, c := range cases {
		write(t, filepath.Join(dir, FileName("/x")), c, 0o600)
		_, err := Load(home, "/x", Host{})
		if err == nil {
			t.Errorf("%s: accepted", name)
		} else if !strings.Contains(err.Error(), filepath.Join(dir, FileName("/x"))) {
			t.Errorf("%s: error lacks path: %v", name, err)
		}
	}
}

// prepareTop prepares the grants as the top level only.
func prepareTop(g Grants, home, cwd string) (spec.Prepared, error) {
	top := spec.Source{Origin: spec.OriginProject, Mounts: g.Mounts, Ports: g.Ports, Allow: g.Allow, Env: g.Env}
	return spec.PrepareSources([]spec.Source{top}, home, cwd)
}

// parseAndPrepare decodes text with Parse and runs spec.PrepareSources on the result.
func parseAndPrepare(text string, vars Variables) error {
	p, err := Parse([]byte(text), vars)
	if err != nil {
		return err
	}
	_, err = prepareTop(p.Grants, "/home/u", "/home/u/proj")
	return err
}

// spec.PrepareSources checks the allow and env values. Load does not check them.
func TestValueErrors(t *testing.T) {
	cases := map[string]string{
		"bad allow":      "allow: ['a b']\n",
		"allow empty":    "allow: ['']\n",
		"allow port 0":   "allow: ['a.com:0']\n",
		"allow port big": "allow: ['a.com:65536']\n",
		"allow no port":  "allow: ['a.com:']\n",
		"allow slash":    "allow: ['a.com/x']\n",
		"allow url":      "allow: ['https://a.com']\n",
		"allow bracket":  "allow: ['[a.com]:80']\n",
		"allow v4 in []": "allow: ['[1.2.3.4]']\n",
		"allow wildcard": "allow: ['*.a.com']\n",
		"allow zone":     "allow: ['fe80::1%eth0']\n",
		"env bad":        "env: ['A-B']\n",
		"env digit":      "env: ['1A']\n",
		"env empty":      "env: ['']\n",
		"env equals":     "env: ['A=b']\n",
	}
	for name, c := range cases {
		if err := parseAndPrepare(c, Variables{}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestTooLarge(t *testing.T) {
	home, dir := setup(t)
	path := filepath.Join(dir, FileName("/x"))
	write(t, path, "# "+strings.Repeat("x", maxSize-2), 0o600)
	if _, err := Load(home, "/x", Host{}); err != nil {
		t.Errorf("project file of exactly 1 MiB refused: %v", err)
	}
	write(t, path, "# "+strings.Repeat("x", maxSize-1), 0o600)
	_, err := Load(home, "/x", Host{})
	var r *Refusal
	if !errors.As(err, &r) {
		t.Fatalf("want *Refusal, got %v", err)
	}
	if r.Path != path || r.Problem != "the project file is larger than 1048576 bytes" || r.Fix != "shorten the project file to 1 MiB or less" {
		t.Errorf("refusal = %+v", *r)
	}
	want := path + ": the project file is larger than 1048576 bytes. Fix: shorten the project file to 1 MiB or less"
	if err.Error() != want {
		t.Errorf("message %q, want %q", err, want)
	}
}

func TestAllowValid(t *testing.T) {
	for _, a := range []string{"a", "a.com", "A.COM", "a-b.c_d.com", "a.com.", "a.com:443", "1.2.3.4", "1.2.3.4:80", "[::1]", "[::1]:8080", "localhost:3000", "xn--e1afmkfd.com"} {
		if err := allowErr(a); err != nil {
			t.Errorf("%q: %v", a, err)
		}
	}
}

func allowErr(a string) error {
	return parseAndPrepare("allow: ['"+a+"']\n", Variables{})
}

func TestAllowBareIPv6(t *testing.T) {
	for _, a := range []string{"::1", "2001:db8::1", "::ffff:1.2.3.4", "fe80::1%eth0"} {
		err := allowErr(a)
		if err == nil || !strings.Contains(err.Error(), "brackets") {
			t.Errorf("%q: want a brackets error, got %v", a, err)
		}
	}
}

func TestAllowZone(t *testing.T) {
	for _, a := range []string{"[fe80::1%eth0]", "[fe80::1%eth0]:443"} {
		err := allowErr(a)
		if err == nil || !strings.Contains(err.Error(), "zones") {
			t.Errorf("%q: want a zones error, got %v", a, err)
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
	// A sibling with a common name prefix is not an overlap.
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
			"cwd is home":          {home, nil},
			"cwd is .config":       {filepath.Dir(dir), nil},
			"cwd is directory":     {dir, nil},
			"cwd inside directory": {filepath.Join(dir, "sub", "deeper"), nil},
			"rw is home":           {other, []string{home}},
			"rw is .config":        {other, []string{filepath.Dir(dir)}},
			"rw is directory":      {other, []string{dir}},
			"rw inside directory":  {other, []string{filepath.Join(dir, "x")}},
			"rw spelled with ..":   {other, []string{filepath.Join(home, "x", "..", ".config")}},
			"rw is /":              {other, []string{"/"}},
		}
		for name, c := range cases {
			err := CheckOverlap(home, c.cwd, c.rw)
			if err == nil {
				t.Errorf("existing=%v %s: no refusal", existing, name)
				continue
			}
			wantRefusal(t, err, "overlaps the config directory")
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

	// ~/.config is a symlink into the working directory.
	os.Symlink(filepath.Join(proj, "cfg"), filepath.Join(home, ".config"))
	err := CheckOverlap(home, proj, nil)
	wantRefusal(t, err, "overlaps")
	err = CheckOverlap(home, root+"/elsewhere", []string{filepath.Join(proj, "cfg")})
	wantRefusal(t, err, "overlaps")
	if err := CheckOverlap(home, root+"/elsewhere", nil); err != nil {
		t.Error(err)
	}
	os.Remove(filepath.Join(home, ".config"))

	// ~/.config/masen is a symlink into the working directory (the target is missing).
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

	// A symlink loop.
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
		p, err := Parse([]byte(text), Variables{})
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		if len(p.Ports) != 2 || p.Ports[0] != "3000" || p.Ports[1] != "8080:3000" {
			t.Errorf("%q: ports %q", text, p.Ports)
		}
	}
	for _, text := range []string{"ports: {a: b}\n", "ports: [[3000]]\n", "ports: 3000\n", "ports: [{a: b}]\n"} {
		if _, err := Parse([]byte(text), Variables{}); err == nil {
			t.Errorf("%q decoded", text)
		}
	}
}

func TestGrantListRefusesNullItems(t *testing.T) {
	items := map[string]string{
		"NULL":  "[NULL, a]",
		"~":     "[a, ~]",
		"bare":  "\n  - a\n  -\n",
	}
	for _, field := range []string{"env", "allow", "ports"} {
		for name, list := range items {
			top := field + ": " + list
			prof := "profiles:\n  - name: p\n    " + field + ": " + strings.ReplaceAll(strings.TrimRight(list, "\n"), "\n", "\n    ") + "\n"
			for level, text := range map[string]string{"top": top, "profile": prof} {
				_, err := Parse([]byte(text), Variables{})
				if err == nil || !strings.Contains(err.Error(), "null item in a grant list. Remove the item or quote the name") {
					t.Errorf("%s %s %s: error = %v", field, name, level, err)
				}
			}
		}
	}
	// The anchor is outside the list, so the alias is the only null item.
	for _, field := range []string{"env", "allow", "ports"} {
		top := "mounts:\n  x: &n\n" + field + ": [a, *n]\n"
		prof := "mounts:\n  x: &n\nprofiles:\n  - name: p\n    " + field + ": [*n]\n"
		for _, text := range []string{top, prof} {
			if _, err := Parse([]byte(text), Variables{}); err == nil || !strings.Contains(err.Error(), "null item in a grant list") {
				t.Errorf("%q: error = %v", text, err)
			}
		}
	}
	_, err := Parse([]byte("env: [a, ~]\n"), Variables{})
	if err == nil || !strings.HasPrefix(err.Error(), "line 1: null item") {
		t.Errorf("error = %v", err)
	}
}

func TestGrantListKeepsValidLists(t *testing.T) {
	text := "env: [\"NULL\", \"~\"]\nallow: []\nports: [3000, \"null\"]\nmounts:\n  x:\nprofiles:\n  - name: p\n    env:\n    allow: []\n"
	p, err := Parse([]byte(text), Variables{})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Env) != 2 || p.Env[0] != "NULL" || p.Env[1] != "~" || len(p.Ports) != 2 || p.Ports[0] != "3000" {
		t.Errorf("env %q ports %q", p.Env, p.Ports)
	}
}

// Of several unknown fields, Parse reports only the first, on one line.
func TestDecodeFirstIssue(t *testing.T) {
	home, dir := setup(t)
	cases := map[string]string{
		"mount: {}\nother: 1\n": `line 1: unknown project file field "mount"`,
		"allow: []\nbogus: 1\n": `line 2: unknown project file field "bogus"`,
		"allow: 1\nbogus: 1\n":  "line 1: cannot unmarshal !!int `1` into []string",
	}
	for text, want := range cases {
		write(t, filepath.Join(dir, FileName("/x")), text, 0o600)
		_, err := Load(home, "/x", Host{})
		if err == nil || !strings.HasSuffix(err.Error(), ": "+want) {
			t.Errorf("%q: error = %v, want suffix %q", text, err, want)
		}
		if err != nil && strings.Contains(err.Error(), "\n") {
			t.Errorf("%q: error has a newline: %q", text, err)
		}
	}
}

// An empty file and a file with only comments have no document node. A document
// that holds only a null or an empty mapping has no content to check.
func TestParseWithoutContent(t *testing.T) {
	for _, text := range []string{"", "\n", "# only a comment\n", "---\n", "~\n", "{}\n"} {
		p, err := Parse([]byte(text), Variables{})
		if err != nil || len(p.Mounts)+len(p.Profiles)+len(p.Entrypoints) != 0 {
			t.Errorf("%q: %+v, %v", text, p, err)
		}
	}
}

// The checks run in this order: strict decode, use names, variables, validation.
func TestParseErrorOrder(t *testing.T) {
	const profile = "profiles:\n  - name: git\n"
	tests := []struct{ name, in, want string }{
		{"decode before use", "bogus: 1\nentrypoints:\n  - name: a\n    command: [x]\n    use: [nope]\n", "line 1: unknown project file field \"bogus\""},
		{"use before variable", profile + "mounts:\n  ${masen.Foo}: ro\nentrypoints:\n  - name: a\n    command: [x]\n    use: [nope]\n", `line 8: entrypoint "a" uses profile "nope", which is not in profiles`},
		{"first bad use", profile + "entrypoints:\n  - name: a\n    command: [x]\n    use: [git, one, two]\n", `line 6: entrypoint "a" uses profile "one", which is not in profiles`},
		{"variable in profile before command", "profiles:\n  - name: p\n    mounts:\n      ${masen.Foo}: ro\nentrypoints:\n  - name: a\n    command: [\"${masen.Bar}\"]\n", "line 4: unknown variable ${masen.Foo}. Use one of: " + knownVariables},
		{"two documents", "mounts: {}\n---\nmounts: {}\n", "the project file must contain exactly one YAML document"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.in), Variables{})
			if err == nil || err.Error() != tt.want {
				t.Errorf("got %v, want %q", err, tt.want)
			}
		})
	}
}

// A use list that is an alias is refused by the decoder, with the line of the alias.
// A valid alias before a bad use name does not change the line of the name.
func TestParseUseWithAliases(t *testing.T) {
	tests := []struct{ in, want string }{
		{"profiles:\n  - name: git\nentrypoints:\n  - name: a\n    command: [x]\n    use: &u [git]\n  - name: b\n    command: [x]\n    use: *u\n", "line 9: entrypoint use must be a list of profile names"},
		{"profiles:\n  - &p {name: git}\n  - *p\n", "line 3: a profile must be a mapping with name and optional mounts, env, allow and ports"},
		{"allow: &a [example.com]\nprofiles:\n  - name: git\n    allow: *a\nentrypoints:\n  - name: a\n    command: [x]\n    use: [git, nope]\n", `line 8: entrypoint "a" uses profile "nope", which is not in profiles`},
	}
	for _, tt := range tests {
		_, err := Parse([]byte(tt.in), Variables{})
		if err == nil || err.Error() != tt.want {
			t.Errorf("%q: got %v, want %q", tt.in, err, tt.want)
		}
	}
}
