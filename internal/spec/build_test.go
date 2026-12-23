package spec

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixture is a fake host below a temporary root. The paths that the tests give
// to it are virtual absolute paths ("/home/u/proj").
type fixture struct {
	t    *testing.T
	root string
}

func newFixture(t *testing.T) *fixture {
	// A short root keeps the Unix socket paths shorter than the length limit.
	root, err := os.MkdirTemp("", "sp")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	f := &fixture{t: t, root: root}
	f.dirs("/home/u/proj", "/usr", "/etc")
	return f
}

func (f *fixture) dirs(ps ...string) {
	for _, p := range ps {
		if err := os.MkdirAll(f.root+p, 0o755); err != nil {
			f.t.Fatal(err)
		}
	}
}

func (f *fixture) files(ps ...string) {
	for _, p := range ps {
		f.dirs(filepath.Dir(p))
		if err := os.WriteFile(f.root+p, nil, 0o644); err != nil {
			f.t.Fatal(err)
		}
	}
}

func (f *fixture) link(p, target string) {
	f.dirs(filepath.Dir(p))
	if err := os.Symlink(target, f.root+p); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) input() Input {
	return Input{
		Prepared: mustPrepare(f.t, "/home/u", "/home/u/proj", nil, nil, nil, nil),
		Env:      []string{"HOME=/home/u", "PATH=/usr/bin"},
		Masen:    "/opt/masen",
		fs:       rootFS{f.root},
	}
}

// mustPrepare runs Prepare and stops the test if there is an error.
func mustPrepare(t *testing.T, home, cwd string, mounts []MountEntry, ports, allow, envKeys []string) Prepared {
	t.Helper()
	p, err := prepareTop(mounts, ports, allow, envKeys, home, cwd)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func (f *fixture) build(project, cli []MountEntry) (Spec, error) {
	in := f.input()
	p, err := prepareTop(project, nil, nil, nil, "/home/u", "/home/u/proj")
	if err != nil {
		return Spec{}, err
	}
	in.Prepared, in.CLI = p, cli
	s, err := Build(in)
	if err == nil {
		checkSelfBinds(f.t, s)
	}
	return s, err
}

// checkSelfBinds checks the self-bind invariant. The nearest enclosing directory
// mount of each self-bind, that is not a self-bind, is rw or overlay. The
// self-bind has the mode of that mount. Its source is the source of the parent
// plus the relative path.
func checkSelfBinds(t *testing.T, s Spec) {
	t.Helper()
	for _, m := range s.Mounts {
		if !m.SelfBind {
			continue
		}
		var p *Mount
		for i := range s.Mounts {
			c := &s.Mounts[i]
			if !c.SelfBind && c.Dir && inside(m.Dest, c.Dest) && (p == nil || depth(c.Dest) > depth(p.Dest)) {
				p = c
			}
		}
		if p == nil {
			t.Errorf("self-bind %s has no parent", m.Dest)
			continue
		}
		if !p.Mode.writable() {
			t.Errorf("self-bind %s under %s parent %s", m.Dest, p.Mode, p.Dest)
		}
		if m.Mode != p.Mode {
			t.Errorf("self-bind %s mode %s, parent %s has %s", m.Dest, m.Mode, p.Dest, p.Mode)
		}
		if want := p.Source + strings.TrimPrefix(m.Dest, p.Dest); m.Source != want {
			t.Errorf("self-bind %s source %s, want %s", m.Dest, m.Source, want)
		}
	}
}

func me(p string, m Mode) MountEntry { return MountEntry{Path: p, Mode: m} }

func find(s Spec, dest string) (Mount, bool) {
	for _, m := range s.Mounts {
		if m.Dest == dest {
			return m, true
		}
	}
	return Mount{}, false
}

func mustFind(t *testing.T, s Spec, dest string) Mount {
	t.Helper()
	m, ok := find(s, dest)
	if !ok {
		t.Fatalf("no mount at %s in %v", dest, dests(s))
	}
	return m
}

func dests(s Spec) []string {
	var d []string
	for _, m := range s.Mounts {
		d = append(d, m.Dest)
	}
	return d
}

func wantErr(t *testing.T, err error, parts ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, p := range parts {
		if !strings.Contains(err.Error(), p) {
			t.Errorf("error %q lacks %q", err, p)
		}
	}
}

func TestParseMode(t *testing.T) {
	for in, want := range map[string]Mode{"": ModeRO, "ro": ModeRO, "rw": ModeRW, "hide": ModeHide, "overlay": ModeOverlay, "dev": ModeDev} {
		if got, err := ParseMode(in); err != nil || got != want {
			t.Errorf("%q: %v %v", in, got, err)
		}
	}
	for _, in := range []string{"RW", "rw ", "write", "bind", "Dev"} {
		if _, err := ParseMode(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
	f := newFixture(t)
	_, err := f.build([]MountEntry{me("~", "bogus")}, nil)
	wantErr(t, err, "bogus")
}

func TestResolveMountsPaths(t *testing.T) {
	for in, want := range map[string]string{
		"~": "/home/u", "~/": "/home/u", "~/x/../y": "/home/u/y", "~/.ssh": "/home/u/.ssh",
		"x": "/w/x", "./x/": "/w/x", "../x": "/x", ".": "/w", "/a//b/../c/": "/a/c",
	} {
		got, err := resolveMounts(nil, []MountEntry{me(in, ModeRO)}, OriginProject, "/home/u", "/w")
		if err != nil || got[0].Dest != want {
			t.Errorf("%q: got %+v, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "~root", "~root/x"} {
		if _, err := resolveMounts(nil, []MountEntry{me(in, ModeRO)}, OriginProject, "/home/u", "/w"); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
	got, err := resolveMounts(nil, []MountEntry{me("~/x/../y", ModeRO)}, OriginProject, "/home/u", "/w")
	if err != nil || got[0].Spellings[0].Abs != "/home/u/x/../y" || got[0].Dest != "/home/u/y" {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestMountResolution(t *testing.T) {
	f := newFixture(t)
	f.dirs("/home/u/data", "/real/target")
	f.files("/home/u/.npmrc")
	f.link("/home/u/dot", "/real/target")
	_, err := f.build(
		[]MountEntry{me("~/data", ModeRW), me("~/.npmrc", ""), me("~/dot", ModeRO)},
		[]MountEntry{me("/home/u/proj/../data2/", ModeHide)},
	)
	wantErr(t, err, "data2", "does not exist")
	f.dirs("/home/u/data2")
	s, err := f.build(
		[]MountEntry{me("~/data", ModeRW), me("~/.npmrc", ""), me("~/dot", ModeRO)},
		[]MountEntry{me("/home/u/proj/../data2/", ModeHide)},
	)
	if err != nil {
		t.Fatal(err)
	}
	d := mustFind(t, s, "/home/u/data")
	if d.Mode != ModeRW || d.Origin != OriginProject || !d.Dir || d.Source != "/home/u/data" {
		t.Errorf("%+v", d)
	}
	if n := mustFind(t, s, "/home/u/.npmrc"); n.Mode != ModeRO || n.Dir {
		t.Errorf("%+v", n)
	}
	// A symlink shows its target at the location of the symlink.
	if l := mustFind(t, s, "/home/u/dot"); l.Source != "/real/target" {
		t.Errorf("%+v", l)
	}
	if c := mustFind(t, s, "/home/u/data2"); c.Origin != OriginCLI || c.Mode != ModeHide {
		t.Errorf("%+v", c)
	}
}

func TestMissingPath(t *testing.T) {
	f := newFixture(t)
	_, err := f.build([]MountEntry{me("~/nope", ModeRO)}, nil)
	wantErr(t, err, `mount "~/nope"`, "/home/u/nope does not exist",
		"create it, or fix the entry with masen --edit")
	if strings.Contains(err.Error(), "mkdir") {
		t.Errorf("a file path gets no mkdir hint: %v", err)
	}
	_, err = f.build([]MountEntry{me("~/nope/", ModeRO)}, nil)
	wantErr(t, err, "create the directory, or fix the entry with masen --edit")
	f.dirs("/home/u/dir")
	_, err = f.build([]MountEntry{me("~/dir/sub/x", ModeRO)}, nil)
	wantErr(t, err, `mount "~/dir/sub/x"`, "/home/u/dir/sub does not exist", "masen --edit")
	_, err = f.build(nil, []MountEntry{me("/home/u/cli", ModeRO)})
	wantErr(t, err, "create it, or fix or drop this --mount")
	if strings.Contains(err.Error(), "--edit") {
		t.Errorf("a --mount entry is not fixed with --edit: %v", err)
	}
	_, err = f.build(nil, []MountEntry{me("/home/u/proj/../cli/", ModeRO)})
	wantErr(t, err, "/home/u/cli does not exist", "create the directory, or fix or drop this --mount")
	f.link("/home/u/dangling", "/gone")
	_, err = f.build([]MountEntry{me("~/dangling", ModeRO)}, nil)
	if err == nil {
		t.Error("dangling symlink accepted")
	}
}

func TestMissingPathInProfile(t *testing.T) {
	f := newFixture(t)
	build := func(path string) error {
		first := Source{Origin: ProfileOrigin("one")}
		second := Source{Origin: ProfileOrigin("two"), Mounts: []MountEntry{me(path, ModeRO)}}
		p, err := PrepareSources([]Source{first, second}, "/home/u", "/home/u/proj")
		if err != nil {
			t.Fatal(err)
		}
		in := f.input()
		in.Prepared = p
		_, err = Build(in)
		return err
	}
	err := build("~/nope")
	if err == nil || err.Error() != `profile two: mount "~/nope": /home/u/nope does not exist. Check the path or update the profile with masen --edit` {
		t.Errorf("file: %v", err)
	}
	err = build("~/nope/")
	if err == nil || err.Error() != `profile two: mount "~/nope/": /home/u/nope does not exist. Create the directory or update the profile with masen --edit` {
		t.Errorf("directory: %v", err)
	}
	// Two sources write the same path: the first one is named.
	a := Source{Origin: ProfileOrigin("one"), Mounts: []MountEntry{me("~/nope", ModeRO)}}
	b := Source{Origin: ProfileOrigin("two"), Mounts: []MountEntry{me("~/nope", ModeRO)}}
	p, err := PrepareSources([]Source{a, b}, "/home/u", "/home/u/proj")
	if err != nil {
		t.Fatal(err)
	}
	in := f.input()
	in.Prepared = p
	if _, err = Build(in); err == nil || !strings.HasPrefix(err.Error(), "profile one: ") {
		t.Errorf("same path: %v", err)
	}
}

func TestDuplicates(t *testing.T) {
	f := newFixture(t)
	f.dirs("/home/u/x", "/home/u/proj/secrets")
	cases := []struct {
		name         string
		project, cli []MountEntry
	}{
		{"project file ~ and absolute", []MountEntry{me("~/x", ModeRO), me("/home/u/x", ModeRW)}, nil},
		{"project file relative spellings", []MountEntry{me("secrets", ModeRO), me("./secrets/", ModeHide)}, nil},
		{"project file and cli", []MountEntry{me("~/x", ModeRO)}, []MountEntry{me("/home/u/x/", ModeRW)}},
		{"cli and cli", nil, []MountEntry{me("~/x", ModeRO), me("~/x/.", ModeRW)}},
	}
	for _, c := range cases {
		_, err := f.build(c.project, c.cli)
		if err == nil || !strings.Contains(err.Error(), "both resolve to") {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	// The same destination with the same mode merges into one mount.
	s, err := f.build([]MountEntry{me("~/x", ModeRO)}, []MountEntry{me("/home/u/x/", ModeRO)})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, m := range s.Mounts {
		if m.Dest == "/home/u/x" && m.Origin != OriginDefault {
			n++
			if m.Origin != OriginProject {
				t.Errorf("merged mount origin = %v, want the first source", m.Origin)
			}
		}
	}
	if n != 1 {
		t.Errorf("%d mounts for /home/u/x, want 1", n)
	}
	// Different paths are permitted, also when one is a symlink to the other.
	f.link("/home/u/lx", "/home/u/x")
	if _, err := f.build([]MountEntry{me("~/x", ModeRO), me("~/lx", ModeRO)}, nil); err != nil {
		t.Error(err)
	}
}

func TestRefusedPaths(t *testing.T) {
	f := newFixture(t)
	f.dirs("/proc/1", "/dev", "/tmp/x", "/run/masen/y", "/run/user/1000", "/etc/ssh")
	f.files("/dev/kvm", "/run/user/1000/x", "/tmp/x/f", "/etc/ssh/ssh_known_hosts", "/etc/ssh/ssh_config")
	refused := []string{"/", "//", "/proc", "/proc/", "/proc/1/root", "/proc/../proc", "/proc/self", "/dev", "/dev/", "/dev/../dev",
		"/tmp", "/tmp/", "/tmp/x/..", "/run", "/run/", "/run/masen", "/run/masen/", "/run/masen/y",
		"/run/masen/../masen", "/etc/ssh/ssh_config", "/etc/ssh//ssh_config", "/etc/ssh/../ssh/ssh_config",
		"~/../../tmp", "~/../../etc/ssh/ssh_config"}
	for _, p := range refused {
		for _, list := range []string{"top level", "cli"} {
			var prof, cli []MountEntry
			if list == "top level" {
				prof = []MountEntry{me(p, ModeRO)}
			} else {
				cli = []MountEntry{me(p, ModeRO)}
			}
			s, err := f.build(prof, cli)
			if err == nil || !strings.Contains(err.Error(), "refused") {
				t.Errorf("%s (%s): err=%v mounts=%v", p, list, err, dests(s))
			}
		}
	}
	for _, p := range []string{"/dev/kvm", "/run/user/1000/x", "/tmp/x", "/tmp/x/f", "/etc/ssh/ssh_known_hosts", "/run/user"} {
		if _, err := f.build([]MountEntry{me(p, ModeRO)}, nil); err != nil {
			t.Errorf("%s refused: %v", p, err)
		}
	}
}

func TestSymlinkCheck(t *testing.T) {
	f := newFixture(t)
	f.dirs("/home/u/.ssh", "/home/u/proj/.git", "/home/u/other", "/home/u/proj/secrets2", "/home/u/rwdir", "/home/u/dotfiles", "/home/u/ro")
	f.files("/home/u/dotfiles/gitconfig", "/home/u/other/key")
	f.link("/home/u/.gitconfig", "/home/u/dotfiles/gitconfig")
	f.link("/home/u/proj/.git/hooks", "/home/u/.ssh")
	f.link("/home/u/proj/secrets", "/home/u/other")
	f.link("/home/u/rwdir/l", "/home/u/other")
	f.link("/home/u/ro/l", "/home/u/other")
	f.link("/home/u/viacwd", "/home/u/proj")
	f.files("/home/u/proj/plain")

	// Planted symlinks in the working directory are refused, from each source.
	for _, e := range []MountEntry{me(".git/hooks", ModeRO), me("secrets/key", ModeHide), me("/home/u/proj/secrets", ModeRO)} {
		for _, cli := range []bool{false, true} {
			var prof, c []MountEntry
			if cli {
				c = []MountEntry{e}
			} else {
				prof = []MountEntry{e}
			}
			_, err := f.build(prof, c)
			wantErr(t, err, "symlink", "/home/u/proj", "remove the symlink")
		}
	}
	_, err := f.build([]MountEntry{me(".git/hooks", ModeRO)}, nil)
	wantErr(t, err, "/home/u/proj/.git/hooks", "/home/u/.ssh")
	_, err = f.build([]MountEntry{me("secrets/key", ModeHide)}, nil)
	wantErr(t, err, "/home/u/proj/secrets", "/home/u/other")

	// The check also applies when the working directory is not rw.
	for _, m := range []Mode{ModeRO, ModeOverlay} {
		_, err = f.build([]MountEntry{me(".", m), me(".git/hooks", ModeRO)}, nil)
		wantErr(t, err, "symlink")
	}

	// Inside an rw mount, the check refuses the symlink. In ro and overlay mounts, the same symlink is permitted.
	_, err = f.build([]MountEntry{me("~/rwdir", ModeRW), me("~/rwdir/l/key", ModeRO)}, nil)
	wantErr(t, err, "/home/u/rwdir/l")
	_, err = f.build([]MountEntry{me("~/rwdir/l/key", ModeRO), me("~/rwdir", ModeRW)}, nil)
	wantErr(t, err, "/home/u/rwdir/l") // the order of the entries does not matter
	if _, err = f.build([]MountEntry{me("~/ro", ModeRO), me("~/ro/l/key", ModeRO)}, nil); err != nil {
		t.Error(err)
	}
	if _, err = f.build([]MountEntry{me("~/ro", ModeOverlay), me("~/ro/l/key", ModeRO)}, nil); err != nil {
		t.Error(err)
	}

	// The check also finds a symlink that goes through another symlink into the working directory.
	f.link("/home/u/proj/inner", "/home/u/other")
	_, err = f.build([]MountEntry{me("~/viacwd/inner/key", ModeRO)}, nil)
	wantErr(t, err, "symlink")

	// Outside the writable places, symlinks work.
	s, err := f.build([]MountEntry{me("~/.gitconfig", ModeRO)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if m := mustFind(t, s, "/home/u/.gitconfig"); m.Source != "/home/u/dotfiles/gitconfig" {
		t.Errorf("%+v", m)
	}
	// A symlink that is the rw mount itself is permitted, because the agent cannot replace it.
	if _, err = f.build([]MountEntry{me("~/viacwd", ModeRW)}, nil); err != nil {
		t.Error(err)
	}
}

func TestOrderAndDefaults(t *testing.T) {
	f := newFixture(t)
	f.dirs("/home/u/b", "/home/u/a/deep", "/home/u/proj/sub", "/lib", "/sbin", "/etc/NetworkManager/system-connections", "/etc/environment.d", "/etc/ssh")
	f.link("/bin", "usr/bin")
	f.link("/lib64", "usr/lib64")
	f.files("/etc/machine-id", "/etc/fstab", "/etc/ssh/ssh_config", "/etc/ssh/ssh_host_rsa_key", "/etc/ssh/ssh_host_rsa_key.pub", "/etc/ssh/ssh_known_hosts")
	s, err := f.build([]MountEntry{me("~/b", ModeRO), me("~/a/deep", ModeRO), me("~/a", ModeRO), me("sub", ModeHide)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < len(s.Mounts); i++ {
		p, c := s.Mounts[i-1].Dest, s.Mounts[i].Dest
		if depth(p) > depth(c) || depth(p) == depth(c) && p >= c {
			t.Errorf("order: %s before %s", p, c)
		}
	}

	for _, d := range []string{"/usr", "/etc", "/lib", "/sbin"} {
		if m := mustFind(t, s, d); m.Mode != ModeRO || !m.Dir || m.Origin != OriginDefault {
			t.Errorf("%s: %+v", d, m)
		}
	}
	if m := mustFind(t, s, "/bin"); m.Symlink != "usr/bin" || m.Source != "" {
		t.Errorf("/bin: %+v", m)
	}
	if m := mustFind(t, s, "/lib64"); m.Symlink != "usr/lib64" {
		t.Errorf("/lib64: %+v", m)
	}
	for _, d := range []string{"/lib32", "/libx32", "/etc/hostid", "/etc/crypttab", "/etc/subuid", "/etc/wpa_supplicant", "/etc/environment", "/etc/ssh/ssh_host_rsa_key.pub"} {
		if _, ok := find(s, d); ok {
			t.Errorf("%s should not be mounted", d)
		}
	}
	for _, d := range []string{"/etc/machine-id", "/etc/fstab", "/etc/environment.d", "/etc/NetworkManager/system-connections", "/etc/ssh/ssh_host_rsa_key"} {
		if m := mustFind(t, s, d); m.Mode != ModeHide || !m.Hidden || m.Replaced {
			t.Errorf("%s: %+v", d, m)
		}
	}
	if m := mustFind(t, s, "/etc/environment.d"); !m.Dir {
		t.Error("environment.d should be a directory")
	}
	if m := mustFind(t, s, "/etc/ssh/ssh_config"); !m.Generated || m.Mode != ModeRO {
		t.Errorf("%+v", m)
	}
	if m := mustFind(t, s, "/home/u"); m.Mode != ModeHide || !m.Dir || m.Origin != OriginDefault || m.Replaced {
		t.Errorf("home: %+v", m)
	}
	if m := mustFind(t, s, "/home/u/proj"); m.Mode != ModeRW || m.Origin != OriginDefault || m.Source != "/home/u/proj" {
		t.Errorf("cwd: %+v", m)
	}
	if m := mustFind(t, s, MasenDest); m.Mode != ModeRO || m.Source != "/opt/masen" {
		t.Errorf("masen: %+v", m)
	}
	if s.Home != "/home/u" {
		t.Error(s.Home)
	}
	// /tmp, /run, /dev and /proc are not mounts.
	for _, d := range []string{"/tmp", "/run", "/dev", "/proc"} {
		if _, ok := find(s, d); ok {
			t.Errorf("%s in mounts", d)
		}
	}
	// Without an ssh_config on the host, masen skips it.
	os.Remove(f.root + "/etc/ssh/ssh_config")
	s, _ = f.build(nil, nil)
	if _, ok := find(s, "/etc/ssh/ssh_config"); ok {
		t.Error("ssh_config mounted without a host file")
	}
}

func TestReplacedDefaultsAmongMounts(t *testing.T) {
	f := newFixture(t)
	f.dirs("/home/u/a", "/home/u/b")
	f.files("/etc/machine-id")
	s, err := f.build([]MountEntry{
		me("/home/u/a", ModeRO),
		me("/usr", ModeRW),
		me("/home/u/b", ModeRO),
		me("/etc/machine-id", ModeRO),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"/usr": false, "/etc/machine-id": true}
	for _, m := range s.Mounts {
		hidden, replaced := want[m.Dest]
		if m.Replaced != replaced || m.Hidden != (replaced && hidden) {
			t.Errorf("%s: Replaced=%v Hidden=%v", m.Dest, m.Replaced, m.Hidden)
		}
	}
	if m := mustFind(t, s, "/etc/machine-id"); m.Mode != ModeRO || m.Origin == OriginDefault {
		t.Errorf("machine-id: %+v", m)
	}
}

func TestReplacedDefaults(t *testing.T) {
	f := newFixture(t)
	f.files("/etc/machine-id")
	cases := []struct {
		path string
		dest string
		mode Mode
		hid  bool
	}{
		{"~", "/home/u", ModeRO, false},
		{"/home/u/proj", "/home/u/proj", ModeRO, false},
		{".", "/home/u/proj", ModeOverlay, false},
		{"/etc/machine-id", "/etc/machine-id", ModeRO, true},
		{"/usr", "/usr", ModeRW, false},
		{"/etc", "/etc", ModeOverlay, false},
	}
	for _, c := range cases {
		for _, cli := range []bool{false, true} {
			p, dest := c.path, c.dest
			var prof, cl []MountEntry
			if cli {
				cl = []MountEntry{me(p, c.mode)}
			} else {
				prof = []MountEntry{me(p, c.mode)}
			}
			s, err := f.build(prof, cl)
			if err != nil {
				t.Fatalf("%s: %v", p, err)
			}
			m := mustFind(t, s, dest)
			if !m.Replaced || m.Mode != c.mode || m.Hidden != c.hid || m.Origin == OriginDefault {
				t.Errorf("%s: %+v", p, m)
			}
			n := 0
			for _, x := range s.Mounts {
				if x.Dest == dest {
					n++
				}
			}
			if n != 1 {
				t.Errorf("%s: %d mounts at the path", p, n)
			}
		}
	}
	// Entries at other paths are not replacements.
	f.dirs("/home/u/x")
	s, _ := f.build([]MountEntry{me("~/x", ModeRO)}, nil)
	if mustFind(t, s, "/home/u/x").Replaced {
		t.Error("~/x marked replaced")
	}
	// When masen runs in $HOME, the working directory wins over the empty home.
	in := f.input()
	in.Prepared = mustPrepare(t, "/home/u", "/home/u", nil, nil, nil, nil)
	s, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	checkSelfBinds(t, s)
	if m := mustFind(t, s, "/home/u"); m.Mode != ModeRW {
		t.Errorf("%+v", m)
	}
}

func TestRenameProtection(t *testing.T) {
	f := newFixture(t)
	f.dirs("/home/u/proj/a/b/c", "/w/x/y", "/w/x/y/z", "/home/u/proj/p")
	binds := func(s Spec) []string {
		var b []string
		for _, m := range s.Mounts {
			if m.SelfBind {
				b = append(b, m.Dest)
			}
		}
		return b
	}
	same := func(got, want []string) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			if got[i] != want[i] {
				return false
			}
		}
		return true
	}
	// Inside the working directory (rw by default).
	s, err := f.build([]MountEntry{me("a/b/c", ModeHide)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b := binds(s); !same(b, []string{"/home/u/proj/a", "/home/u/proj/a/b"}) {
		t.Errorf("binds = %v", b)
	}
	if m := mustFind(t, s, "/home/u/proj/a/b"); m.Mode != ModeRW || m.Source != "/home/u/proj/a/b" || !m.Dir {
		t.Errorf("%+v", m)
	}
	// A direct child needs no self-bind.
	s, _ = f.build([]MountEntry{me("p", ModeRO)}, nil)
	if b := binds(s); len(b) != 0 {
		t.Errorf("binds = %v", b)
	}
	// An existing mount in between gets no second bind. Only the gaps get a bind.
	s, _ = f.build([]MountEntry{me("a", ModeRW), me("a/b/c", ModeHide)}, nil)
	if b := binds(s); !same(b, []string{"/home/u/proj/a/b"}) {
		t.Errorf("binds = %v", b)
	}
	// A restrictive parent gets no self-bind, because it would undo the parent.
	s, _ = f.build([]MountEntry{me("a", ModeRO), me("a/b/c", ModeHide)}, nil)
	if b := binds(s); len(b) != 0 {
		t.Errorf("a: ro: binds = %v", b)
	}
	// rw and overlay parents.
	for _, m := range []Mode{ModeRW, ModeOverlay} {
		s, _ = f.build([]MountEntry{me("/w/x", m), me("/w/x/y/z", ModeRO)}, nil)
		if b := binds(s); !same(b, []string{"/w/x/y"}) {
			t.Errorf("%s: binds = %v", m, b)
		}
		if mustFind(t, s, "/w/x/y").Mode != m {
			t.Errorf("%s: self-bind mode", m)
		}
	}
	// ro and hide parents need no self-bind. A replaced read-only working directory also needs none.
	for _, m := range []Mode{ModeRO, ModeHide} {
		s, _ = f.build([]MountEntry{me("/w/x", m), me("/w/x/y/z", ModeRO)}, nil)
		if b := binds(s); len(b) != 0 {
			t.Errorf("%s: binds = %v", m, b)
		}
	}
	s, _ = f.build([]MountEntry{me(".", ModeRO), me("a/b/c", ModeHide)}, nil)
	if b := binds(s); len(b) != 0 {
		t.Errorf("binds = %v", b)
	}
	// The nearest enclosing mount decides, in all modes.
	f.dirs("/home/u/proj/a/b/c/d/e", "/home/u/proj/a/b/secret")
	for name, c := range map[string]struct {
		entries []MountEntry
		want    []string
		mode    Mode
	}{
		"ro parent, hide child":     {[]MountEntry{me("a", ModeRO), me("a/b/secret", ModeHide)}, nil, ""},
		"hide parent, hide child":   {[]MountEntry{me("a", ModeHide), me("a/b/secret", ModeHide)}, nil, ""},
		"rw parent, hide child":     {[]MountEntry{me("a", ModeRW), me("a/b/c", ModeHide)}, []string{"/home/u/proj/a/b"}, ModeRW},
		"overlay parent, ro child":  {[]MountEntry{me("a", ModeOverlay), me("a/b/c", ModeRO)}, []string{"/home/u/proj/a/b"}, ModeOverlay},
		"rw, ro, hide":              {[]MountEntry{me("a", ModeRO), me("a/b", ModeRW), me("a/b/c/d/e", ModeHide)}, []string{"/home/u/proj/a/b/c", "/home/u/proj/a/b/c/d"}, ModeRW},
		"rw, hide, ro (explicit)":   {[]MountEntry{me("a", ModeHide), me("a/b", ModeRO), me("a/b/c/d", ModeRO)}, nil, ""},
		"ro, rw, hide":              {[]MountEntry{me("a", ModeRO), me("a/b", ModeRW), me("a/b/c/d", ModeHide)}, []string{"/home/u/proj/a/b/c"}, ModeRW},
		"ro working directory":      {[]MountEntry{me(".", ModeRO), me("a/b/c", ModeHide)}, nil, ""},
		"hide, ro explicit, nested": {[]MountEntry{me("a", ModeHide), me("a/b", ModeRO), me("a/b/c/d/e", ModeHide)}, nil, ""},
	} {
		s, err := f.build(c.entries, nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		b := binds(s)
		if !same(b, c.want) {
			t.Errorf("%s: binds = %v, want %v", name, b, c.want)
		}
		for _, d := range b {
			if mustFind(t, s, d).Mode != c.mode {
				t.Errorf("%s: %s mode", name, d)
			}
		}
	}
	// The default empty home (hide) gets no self-bind.
	s, _ = f.build(nil, nil)
	if b := binds(s); len(b) != 0 {
		t.Errorf("default: binds = %v", b)
	}
	// Self-binds come before the mounts that they protect.
	s, _ = f.build([]MountEntry{me("a/b/c", ModeHide)}, nil)
	d := dests(s)
	pos := map[string]int{}
	for i, x := range d {
		pos[x] = i
	}
	if !(pos["/home/u/proj"] < pos["/home/u/proj/a"] && pos["/home/u/proj/a"] < pos["/home/u/proj/a/b"] && pos["/home/u/proj/a/b"] < pos["/home/u/proj/a/b/c"]) {
		t.Errorf("order: %v", d)
	}
}

func TestSocketDetection(t *testing.T) {
	f := newFixture(t)
	f.dirs("/run/user/1000")
	l, err := net.Listen("unix", f.root+"/run/user/1000/agent")
	if err != nil {
		t.Skip(err)
	}
	defer l.Close()
	f.files("/home/u/file")
	s, err := f.build([]MountEntry{me("/run/user/1000/agent", ModeRW), me("~/file", ModeRO)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if m := mustFind(t, s, "/run/user/1000/agent"); !m.Socket || m.Dir {
		t.Errorf("%+v", m)
	}
	if mustFind(t, s, "/home/u/file").Socket {
		t.Error("file marked as socket")
	}
}

func TestBuildInputErrors(t *testing.T) {
	f := newFixture(t)
	in := f.input()
	in.Env = []string{"PATH=/bin"}
	if _, err := Build(in); err == nil {
		t.Error("missing HOME accepted")
	}
	in = f.input()
	in.Env = []string{"HOME=home"}
	if _, err := Build(in); err == nil {
		t.Error("relative HOME accepted")
	}
	in = f.input()
	in.Prepared = mustPrepare(t, "/home/other", "/home/other/proj", nil, nil, nil, nil)
	wantErr(t, func() error { _, e := Build(in); return e }(), "prepared for the home directory")
	in = f.input()
	in.Masen = ""
	if _, err := Build(in); err == nil {
		t.Error("missing masen path accepted")
	}
	in = f.input()
	in.Prepared = mustPrepare(t, "/home/u", "/home/u/proj", nil, nil, []string{"example.com", "[::1]:8080"}, []string{"UNSET_ONE"})
	s, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	checkSelfBinds(t, s)
	if len(s.Allow) != 2 || len(s.Unset) != 1 {
		t.Errorf("%+v", s)
	}
}

func TestRealFS(t *testing.T) {
	// Smoke test of the real file system path, with symlinks in a temporary directory.
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	cwd := filepath.Join(dir, "proj")
	os.MkdirAll(cwd, 0o755)
	os.MkdirAll(filepath.Join(dir, "real"), 0o755)
	os.Symlink(filepath.Join(dir, "real"), filepath.Join(dir, "lnk"))
	s, err := Build(Input{
		Env: []string{"HOME=" + dir}, Masen: "/opt/masen",
		Prepared: mustPrepare(t, dir, cwd, []MountEntry{me("~/lnk", ModeRO)}, nil, nil, nil),
	})
	if err != nil {
		t.Fatal(err)
	}
	checkSelfBinds(t, s)
	if m := mustFind(t, s, filepath.Join(dir, "lnk")); m.Source != filepath.Join(dir, "real") {
		t.Errorf("%+v", m)
	}
}

func TestRootFSEvalSymlinks(t *testing.T) {
	f := newFixture(t)
	f.dirs("/a/b")
	f.link("/l1", "/a")
	f.link("/a/rel", "b")
	f.link("/a/up", "../a/b")
	f.link("/loop1", "/loop2")
	f.link("/loop2", "/loop1")
	r := rootFS{f.root}
	for in, want := range map[string]string{"/l1/rel": "/a/b", "/l1/up": "/a/b", "/a/../l1": "/a", "/": "/"} {
		if got, err := r.EvalSymlinks(in); err != nil || got != want {
			t.Errorf("%s: %q %v, want %q", in, got, err, want)
		}
	}
	if _, err := r.EvalSymlinks("/loop1"); err == nil {
		t.Error("loop accepted")
	}
	if _, err := r.EvalSymlinks("/nope"); err == nil {
		t.Error("missing accepted")
	}
}

// The file manual/exit-codes.md quotes these messages, with /home/you for /home/u.
func TestMissingPathMessagesAreQuoted(t *testing.T) {
	f := newFixture(t)
	_, err := f.build([]MountEntry{me("~/x", ModeRO)}, nil)
	if err == nil {
		t.Fatal("accepted")
	}
	const projectMsg = `masen: mount "~/x": /home/u/x does not exist; create it, or fix the entry with masen --edit`
	if got := "masen: " + err.Error(); got != projectMsg {
		t.Errorf("error = %q, want %q", got, projectMsg)
	}
	_, err = f.build(nil, []MountEntry{me("/home/u/x", ModeRO)})
	if err == nil || err.Error() != `mount "/home/u/x": /home/u/x does not exist; create it, or fix or drop this --mount` {
		t.Errorf("--mount error = %v", err)
	}
	_, err = f.build([]MountEntry{me("~/x/", ModeRO)}, nil)
	if err == nil || !strings.Contains(err.Error(), "create the directory, or fix") {
		t.Errorf("directory error = %v", err)
	}
	for _, name := range []string{"mounts.md", "exit-codes.md"} {
		page, err := os.ReadFile("../../manual/" + name)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"masen: profile vscode: mount \"~/x\": /home/you/x does not exist. Check the path or update the profile with masen --edit",
			"Create the directory or update the profile with masen --edit",
		} {
			if !strings.Contains(string(page), want) {
				t.Errorf("manual/%s does not quote %q", name, want)
			}
		}
	}
	page, rerr := os.ReadFile("../../manual/exit-codes.md")
	if rerr != nil {
		t.Fatal(rerr)
	}
	for _, want := range []string{
		strings.ReplaceAll(projectMsg, "/home/u/", "/home/you/"),
		"...; create it, or fix or drop this --mount",
		`masen: mount "missing files/": /home/you/project/missing files does not exist; create the directory, or fix or drop this --mount`,
	} {
		if !strings.Contains(string(page), want) {
			t.Errorf("manual/exit-codes.md does not quote %q", want)
		}
	}
}

func TestProfileNamedInPathErrors(t *testing.T) {
	f := pathFixture(t)
	f.dirs("/home/u/proj", "/home/u/private")
	f.link("/home/u/proj/planted", "/home/u/private")
	build := func(path string, mode Mode) error {
		src := Source{Origin: ProfileOrigin("tools"), Mounts: []MountEntry{me(path, mode)}}
		p, err := PrepareSources([]Source{src}, "/home/u", "/home/u/proj")
		if err != nil {
			t.Fatal(err)
		}
		in := f.input()
		in.Prepared = p
		_, err = Build(in)
		return err
	}
	err := build("~/left/notes/", ModeRO)
	want := `profile tools: mount "~/left/notes/": /home/u/left/notes is not a directory`
	if err == nil || err.Error() != want {
		t.Errorf("file with slash: %v", err)
	}
	err = build("~/left/link/../notes", ModeRO)
	want = `profile tools: mount "~/left/link/../notes" changes target after cleaning. Use the direct path`
	if err == nil || err.Error() != want {
		t.Errorf("changed target: %v", err)
	}
	err = build("planted", ModeRO)
	want = `profile tools: mount "planted": /home/u/proj/planted is a symlink to /home/u/private inside the writable directory /home/u/proj; remove the symlink or mount the target path directly`
	if err == nil || err.Error() != want {
		t.Errorf("symlink in a writable directory: %v", err)
	}
	err = build("~/left/notes", ModeDev)
	want = `profile tools: mount "~/left/notes": dev needs a device node, and this is a regular file; use ro, rw, overlay or hide`
	if err == nil || err.Error() != want {
		t.Errorf("wrong file type: %v", err)
	}
	page, rerr := os.ReadFile("../../manual/mounts.md")
	if rerr != nil {
		t.Fatal(rerr)
	}
	quote := `masen: profile tools: mount "~/cache/": /home/you/cache is not a directory`
	if !strings.Contains(string(page), quote) {
		t.Errorf("manual/mounts.md does not quote %q", quote)
	}
}

// Only a profile is named in a link or file type error. If two sources share a
// mount, a link error names the source that wrote the path with the link.
func TestOriginInLinkAndTypeErrors(t *testing.T) {
	f := pathFixture(t)
	f.dirs("/home/u/proj/d", "/home/u/private")
	f.files("/home/u/proj/e")
	f.link("/home/u/proj/planted", "/home/u/private")
	f.link("/home/u/proj/self", "d")
	const linkErr = `mount "planted": /home/u/proj/planted is a symlink to /home/u/private inside the writable directory /home/u/proj; remove the symlink or mount the target path directly`
	const typeErr = `mount "~/left/notes": dev needs a device node, and this is a regular file; use ro, rw, overlay or hide`
	link := []MountEntry{me("planted", ModeRO)}
	dev := []MountEntry{me("~/left/notes", ModeDev)}
	shared := []Source{
		{Origin: ProfileOrigin("a"), Mounts: []MountEntry{me("e", ModeRO)}},
		{Origin: ProfileOrigin("b"), Mounts: []MountEntry{me("self/../e", ModeRO)}},
	}
	tests := []struct {
		name    string
		sources []Source
		cli     []MountEntry
		want    string
	}{
		{"link, top level", []Source{{Origin: OriginProject, Mounts: link}}, nil, linkErr},
		{"link, command line", nil, link, linkErr},
		{"type, top level", []Source{{Origin: OriginProject, Mounts: dev}}, nil, typeErr},
		{"type, command line", nil, dev, typeErr},
		{"link, second profile", shared, nil, `profile b: mount "self/../e": /home/u/proj/self is a symlink to d inside the writable directory /home/u/proj; remove the symlink or mount the target path directly`},
	}
	for _, tt := range tests {
		p, err := PrepareSources(tt.sources, "/home/u", "/home/u/proj")
		if err != nil {
			t.Fatal(err)
		}
		in := f.input()
		in.Prepared, in.CLI = p, tt.cli
		if _, err := Build(in); err == nil || err.Error() != tt.want {
			t.Errorf("%s: error = %v, want %q", tt.name, err, tt.want)
		}
	}
}
