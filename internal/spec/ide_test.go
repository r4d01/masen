package spec

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"
)

const ideDir = "/home/u/.claude/ide"

func ideFixture(t *testing.T) *fixture {
	f := newFixture(t)
	f.dirs(ideDir)
	f.files(ideDir + "/12345.lock")
	return f
}

func ideInput(f *fixture, window bool) Input {
	in := f.input()
	in.IDEDir = ideDir
	if window {
		in.IDE = &IDE{Lock: ideDir + "/12345.lock", Port: 12345}
	}
	return in
}

func findMount(s Spec, dest string) (Mount, bool) {
	for _, m := range s.Mounts {
		if m.Dest == dest && !m.SelfBind {
			return m, true
		}
	}
	return Mount{}, false
}

func TestIDEMountAdded(t *testing.T) {
	f := ideFixture(t)
	s, err := Build(ideInput(f, true))
	if err != nil {
		t.Fatal(err)
	}
	m, ok := findMount(s, ideDir)
	if !ok || m.Mode != ModeRO || m.Origin != OriginIDE || !m.Dir {
		t.Fatalf("mount = %+v %v", m, ok)
	}
	if OriginIDE.String() != "claude: ide" {
		t.Errorf("origin prints %q", OriginIDE)
	}
	if s.IDE == nil || s.IDE.Port != 12345 || s.IDE.Dir != ideDir || s.IDE.Lock != ideDir+"/12345.lock" {
		t.Errorf("Spec.IDE = %+v", s.IDE)
	}
}

func TestIDENilWithoutInput(t *testing.T) {
	f := ideFixture(t)
	s, err := Build(ideInput(f, false))
	if err != nil {
		t.Fatal(err)
	}
	if s.IDE != nil {
		t.Errorf("Spec.IDE = %+v", s.IDE)
	}
	if _, ok := findMount(s, ideDir); ok {
		t.Error("mount added without a window")
	}
	in := f.input()
	if s, err := Build(in); err != nil || s.IDE != nil {
		t.Errorf("ide off: %+v %v", s.IDE, err)
	}
}

func TestIDEUserEntryDecides(t *testing.T) {
	for _, e := range []MountEntry{
		{"~/.claude/ide", ModeHide},
		{"~/.claude", ModeOverlay},
		{"~", ModeRO},
	} {
		f := ideFixture(t)
		in := ideInput(f, true)
		in.Profile = []MountEntry{e}
		s, err := Build(in)
		if err != nil {
			t.Fatalf("%v: %v", e, err)
		}
		for _, m := range s.Mounts {
			if m.Origin == OriginIDE {
				t.Errorf("%v: mount added: %+v", e, m)
			}
		}
	}
}

func TestIDEEntryBelowNested(t *testing.T) {
	f := ideFixture(t)
	in := ideInput(f, true)
	in.Profile = []MountEntry{{"~/.claude/ide/12345.lock", ModeHide}}
	s, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if m, ok := findMount(s, ideDir); !ok || m.Origin != OriginIDE {
		t.Errorf("added mount: %+v %v", m, ok)
	}
	var parent, child = -1, -1
	for i, m := range s.Mounts {
		switch m.Dest {
		case ideDir:
			parent = i
		case ideDir + "/12345.lock":
			child = i
		}
	}
	if parent < 0 || child < parent {
		t.Errorf("order: parent %d child %d", parent, child)
	}
}

func TestIDEPortClash(t *testing.T) {
	f := ideFixture(t)
	want := `port "12345": sandbox port 12345 is the VS Code window's port (claude: ide, ` + ideDir + `/12345.lock); let the program listen on another port, or set ide to false`
	for _, set := range []func(*Input){
		func(in *Input) { in.Ports = []string{"12345"} },
		func(in *Input) { in.CLIPorts = []string{"12345"} },
	} {
		in := ideInput(f, true)
		set(&in)
		_, err := Build(in)
		if err == nil || err.Error() != want {
			t.Errorf("err = %v", err)
		}
	}
	in := ideInput(f, true)
	in.Ports = []string{"12345:3000"}
	if _, err := Build(in); err != nil {
		t.Errorf("host port equal to the window's: %v", err)
	}
	in = ideInput(f, false)
	in.Ports = []string{"12345"}
	if _, err := Build(in); err != nil {
		t.Errorf("clash without a window: %v", err)
	}
	// The clash comes first, before a missing mount path.
	in = ideInput(f, true)
	in.Ports = []string{"12345"}
	in.Profile = []MountEntry{{"~/missing", ModeRO}}
	if _, err := Build(in); err == nil || err.Error() != want {
		t.Errorf("err = %v", err)
	}
}

func writableMsg(through string) string {
	return "claude: ide: " + ideDir + " would be writable inside the sandbox through " + through +
		"; a program there could plant a lock file that a later run follows; mount " + ideDir + " ro, overlay or hide, or set ide to false"
}

func TestIDEWritable(t *testing.T) {
	cases := []struct {
		name    string
		window  bool
		profile []MountEntry
		cli     []MountEntry
		cwd     string
		setup   func(f *fixture)
		want    string // error, or "" for accepted
	}{
		{"claude rw", true, []MountEntry{{"~/.claude", ModeRW}}, nil, "", nil, `"~/.claude" (profile, rw)`},
		{"claude rw no window", false, []MountEntry{{"~/.claude", ModeRW}}, nil, "", nil, `"~/.claude" (profile, rw)`},
		{"ide child rw", true, []MountEntry{{"~/.claude/ide/x", ModeRW}}, nil, "", func(f *fixture) { f.dirs("/home/u/.claude/ide/x") }, `"~/.claude/ide/x" (profile, rw)`},
		{"cli claude rw", true, nil, []MountEntry{{"~/.claude", ModeRW}}, "", nil, `"~/.claude" (command line, rw)`},
		{"cwd is claude with window", true, nil, nil, "/home/u/.claude", nil, "the current folder /home/u/.claude"},
		{"cwd is ide folder with window", true, nil, nil, ideDir, nil, "the current folder " + ideDir},
		{"cwd is claude", false, nil, nil, "/home/u/.claude", nil, "the current folder /home/u/.claude"},
		{"cwd is home", false, nil, nil, "/home/u", nil, "the current folder /home/u"},
		{"missing folder", true, []MountEntry{{"~/.claude", ModeRW}}, nil, "", func(f *fixture) {}, `"~/.claude" (profile, rw)`},
		{"claude rw plus ide ro", true, []MountEntry{{"~/.claude", ModeRW}, {"~/.claude/ide", ModeRO}}, nil, "", nil, ""},
		{"claude overlay", true, []MountEntry{{"~/.claude", ModeOverlay}}, nil, "", nil, ""},
		{"claude hide", true, []MountEntry{{"~/.claude", ModeHide}}, nil, "", nil, ""},
		{"nothing", true, nil, nil, "", nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			if c.name != "missing folder" {
				f.dirs(ideDir)
				f.files(ideDir + "/12345.lock")
			} else {
				f.dirs("/home/u/.claude")
			}
			if c.setup != nil {
				c.setup(f)
			}
			in := ideInput(f, c.window)
			in.Profile, in.CLI = c.profile, c.cli
			if c.cwd != "" {
				in.Cwd = c.cwd
				f.dirs(c.cwd)
			}
			if c.name == "missing folder" {
				in.IDE = nil
			}
			_, err := Build(in)
			if c.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || err.Error() != writableMsg(c.want) {
				t.Fatalf("err = %v\nwant   %s", err, writableMsg(c.want))
			}
		})
	}
}

func TestIDEWritableIDEDirEmpty(t *testing.T) {
	f := ideFixture(t)
	in := f.input()
	in.Profile = []MountEntry{{"~/.claude", ModeRW}}
	if _, err := Build(in); err != nil {
		t.Fatal(err)
	}
}

func TestIDEDirSymlinkIntoProject(t *testing.T) {
	f := newFixture(t)
	f.dirs("/home/u/proj/c/ide")
	f.link("/home/u/.claude", "/home/u/proj/c")
	for _, window := range []bool{false, true} {
		in := ideInput(f, window)
		_, err := Build(in)
		if err == nil || !strings.Contains(err.Error(), "would be writable inside the sandbox through the current folder /home/u/proj") {
			t.Errorf("window %v: err = %v", window, err)
		}
	}
}

func TestIDEDirBehindSymlinkInCwd(t *testing.T) {
	f := newFixture(t)
	f.dirs("/home/u/real/ide")
	f.link("/home/u/.claude", "/home/u/real")
	in := ideInput(f, true)
	in.Cwd = "/home/u"
	_, err := Build(in)
	if err == nil || !strings.Contains(err.Error(), "is a symlink to /home/u/real inside the writable folder /home/u") {
		t.Fatalf("err = %v", err)
	}
}

func TestIDEWritableLockFolder(t *testing.T) {
	cases := []struct {
		name    string
		window  bool
		profile []MountEntry
		cwd     string
		setup   func(f *fixture)
		want    string // the "through" part, or "" for accepted
	}{
		{"cwd is ide folder no window", false, nil, ideDir, nil, "the current folder " + ideDir},
		{"cwd claude, folder missing", false, nil, "/home/u/.claude", func(f *fixture) {
			f.dirs("/home/u/.claude")
			if err := os.Remove(f.root + ideDir); err != nil {
				f.t.Fatal(err)
			}
			if _, err := os.Lstat(f.root + ideDir); !errors.Is(err, fs.ErrNotExist) {
				f.t.Fatalf("lock folder present, Lstat err = %v", err)
			}
		}, "the current folder /home/u/.claude"},
		{"symlink into rw mount", true, []MountEntry{{"~/data", ModeRW}}, "", nil, `"~/data" (profile, rw)`},
		{"symlink into rw mount no window", false, []MountEntry{{"~/data", ModeRW}}, "", nil, `"~/data" (profile, rw)`},
		{"symlink into rw mount, ro below", true, []MountEntry{{"~/data", ModeRW}, {"~/data/c/ide", ModeRO}}, "", nil, ""},
		{"symlink into rw mount, ro below no window", false, []MountEntry{{"~/data", ModeRW}, {"~/data/c/ide", ModeRO}}, "", nil, ""},
		{"symlink into rw mount, ro parent", true, []MountEntry{{"~/data", ModeRW}, {"~/data/c", ModeRO}}, "", nil, ""},
		{"symlink into rw mount, ro parent no window", false, []MountEntry{{"~/data", ModeRW}, {"~/data/c", ModeRO}}, "", nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			if strings.HasPrefix(c.name, "symlink") {
				f.dirs("/home/u/data/c/ide")
				f.files("/home/u/data/c/ide/12345.lock")
				f.link("/home/u/.claude", "/home/u/data/c")
			} else {
				f.dirs(ideDir)
			}
			if c.setup != nil {
				c.setup(f)
			}
			in := ideInput(f, c.window)
			if strings.HasPrefix(c.name, "symlink") && c.window {
				in.IDE.Lock = "/home/u/data/c/ide/12345.lock"
			}
			in.Profile = c.profile
			if c.cwd != "" {
				in.Cwd = c.cwd
				f.dirs(c.cwd)
			}
			_, err := Build(in)
			if c.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || err.Error() != writableMsg(c.want) {
				t.Fatalf("err = %v\nwant   %s", err, writableMsg(c.want))
			}
		})
	}
}
