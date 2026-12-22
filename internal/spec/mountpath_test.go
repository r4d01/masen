package spec

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// pathFixture has the layout of the "left" and "right" directories. The link
// left/link points to ../right/sub, so "left/link/.." is "right" for the
// system, but "left" for a lexical clean.
func pathFixture(t *testing.T) *fixture {
	f := newFixture(t)
	f.dirs("/home/u/right/sub", "/home/u/left")
	f.files("/home/u/left/notes", "/home/u/right/notes")
	f.link("/home/u/left/link", "../right/sub")
	return f
}

func TestAmbiguousSpellingsAreRefused(t *testing.T) {
	f := pathFixture(t)
	for _, p := range []string{
		"../left/link/../notes",
		"/home/u/left/link/../notes",
		"~/left/link/../notes",
		"~/left/link/../notes/",
	} {
		_, err := f.build([]MountEntry{me(p, ModeRO)}, nil)
		if p[len(p)-1] == '/' {
			wantErr(t, err, "is not a directory")
		} else {
			wantErr(t, err, `mount "`+p+`" changes target after cleaning. Use the direct path`)
		}
		_, err = f.build(nil, []MountEntry{me(p, ModeRO)})
		if err == nil {
			t.Errorf("--mount %s accepted", p)
		}
	}
}

func TestCleanTargetMissing(t *testing.T) {
	f := pathFixture(t)
	// right/only exists, left/only does not.
	f.files("/home/u/right/only")
	_, err := f.build([]MountEntry{me("../left/link/../only", ModeRO)}, nil)
	wantErr(t, err, `mount "../left/link/../only" changes target after cleaning`)
}

func TestMissingComponentBeforeDotDot(t *testing.T) {
	f := pathFixture(t)
	_, err := f.build(nil, []MountEntry{me("../left/missing/../notes", ModeRO)})
	wantErr(t, err, `mount "../left/missing/../notes"`, "/home/u/left/missing does not exist",
		"create it, or fix or drop this --mount")
}

func TestNotADirectory(t *testing.T) {
	f := pathFixture(t)
	for _, p := range []string{"../left/notes/", "../left/notes/.", "../left/notes/../notes", "../left/notes//"} {
		for _, project := range [][]MountEntry{{me(p, ModeRO)}, nil} {
			var cli []MountEntry
			if project == nil {
				cli = []MountEntry{me(p, ModeRO)}
			}
			_, err := f.build(project, cli)
			wantErr(t, err, `mount "`+p+`": /home/u/left/notes is not a directory`)
		}
	}
	// A link to a file is not a directory either.
	f.link("/home/u/left/flink", "notes")
	_, err := f.build(nil, []MountEntry{me("../left/flink/", ModeRO)})
	wantErr(t, err, "/home/u/left/notes is not a directory")
}

func TestDirectParentsWork(t *testing.T) {
	f := pathFixture(t)
	for _, p := range []string{"../right/sub/../notes", "../right/./notes", "../right//notes", "../left/../right/notes"} {
		s, err := f.build([]MountEntry{me(p, ModeRO)}, nil)
		if err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		if m := mustFind(t, s, "/home/u/right/notes"); m.Source != "/home/u/right/notes" {
			t.Errorf("%s: source %s", p, m.Source)
		}
	}
	// A trailing slash on a directory is fine.
	if _, err := f.build(nil, []MountEntry{me("../right/sub/", ModeRO)}); err != nil {
		t.Error(err)
	}
}

func TestSecondSpellingIsChecked(t *testing.T) {
	f := pathFixture(t)
	good := me("../left/notes", ModeRO)
	bad := me("../left/link/../notes", ModeRO)
	// The bad spelling can come second, from any source pair. The error
	// names it.
	_, err := f.build([]MountEntry{good, bad}, nil)
	wantErr(t, err, `mount "../left/link/../notes" changes target after cleaning`)
	_, err = f.build([]MountEntry{good}, []MountEntry{bad})
	wantErr(t, err, `mount "../left/link/../notes" changes target after cleaning`)
	_, err = f.build(nil, []MountEntry{good, bad})
	wantErr(t, err, `mount "../left/link/../notes" changes target after cleaning`)
	// The bad spelling can come first as well.
	_, err = f.build([]MountEntry{bad}, []MountEntry{good})
	wantErr(t, err, `mount "../left/link/../notes" changes target after cleaning`)
	// A second spelling that is not a directory path is refused too.
	_, err = f.build([]MountEntry{good}, []MountEntry{me("../left/notes/", ModeRO)})
	wantErr(t, err, `mount "../left/notes/": /home/u/left/notes is not a directory`)
	// Good spellings only merge.
	s, err := f.build([]MountEntry{good}, []MountEntry{me("~/left/notes", ModeRO), me("../left/./notes", ModeRO)})
	if err != nil {
		t.Fatal(err)
	}
	mustFind(t, s, "/home/u/left/notes")
}

func TestLinkBeforeDotDotInWritableDirectory(t *testing.T) {
	f := newFixture(t)
	f.dirs("/home/u/proj/sub")
	f.files("/home/u/proj/x")
	f.link("/home/u/proj/link", "sub")
	// "link/../x" and "x" are the same file, so only the link check can refuse it.
	_, err := f.build(nil, []MountEntry{me("link/../x", ModeRO)})
	wantErr(t, err, "symlink", "/home/u/proj/link", "remove the symlink")
	// The same link in a spelling that is not writable is fine.
	f.dirs("/home/u/other/sub")
	f.files("/home/u/other/x")
	f.link("/home/u/other/link", "sub")
	if _, err := f.build(nil, []MountEntry{me("~/other/link/../x", ModeRO)}); err != nil {
		t.Error(err)
	}
	// With rw on the directory, the link is refused.
	_, err = f.build(nil, []MountEntry{me("~/other", ModeRW), me("~/other/link/../x", ModeRO)})
	wantErr(t, err, "symlink", "/home/u/other/link")
}

func TestResolveNotDirectory(t *testing.T) {
	f := pathFixture(t)
	r := rootFS{f.root}
	for _, c := range []struct{ in, want string }{
		{"/home/u/left/notes/", "/home/u/left/notes is not a directory"},
		{"/home/u/left/notes/.", "/home/u/left/notes is not a directory"},
		{"/home/u/left/notes/..", "/home/u/left/notes is not a directory"},
		{"/home/u/left/missing/..", "/home/u/left/missing does not exist"},
	} {
		if _, _, _, err := resolve(r, c.in); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("resolve(%s) error %v, want %q", c.in, err, c.want)
		}
	}
	// ".." follows the resolved path, as the system does.
	got, _, _, err := resolve(r, "/home/u/left/link/../notes")
	if err != nil || got != "/home/u/right/notes" {
		t.Errorf("resolve = %q, %v", got, err)
	}
}

func TestSpellingsAreKept(t *testing.T) {
	home, cwd := "/home/u", "/home/u/proj"
	prev, err := resolveMounts(nil, []MountEntry{me("x", ModeRO)}, OriginProject, home, cwd)
	if err != nil {
		t.Fatal(err)
	}
	// Give the slice spare capacity, so that an append in place would show.
	prev[0].Spellings = append(make([]Spelling, 0, 8), prev[0].Spellings...)
	before := slices.Clone(prev[0].Spellings)

	a, err := resolveMounts(prev, []MountEntry{me("./x", ModeRO), me("x/", ModeRO)}, OriginCLI, home, cwd)
	if err != nil {
		t.Fatal(err)
	}
	b, err := resolveMounts(prev, []MountEntry{me("~/proj/x/.", ModeRO)}, OriginCLI, home, cwd)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(prev[0].Spellings, before) || len(prev[0].Spellings) != 1 {
		t.Errorf("prev changed: %+v", prev[0].Spellings)
	}
	if len(a[0].Spellings) != 3 || len(b[0].Spellings) != 2 {
		t.Fatalf("spellings: %+v and %+v", a[0].Spellings, b[0].Spellings)
	}
	if b[0].Spellings[1].Path != "~/proj/x/." || a[0].Spellings[1].Path != "./x" {
		t.Errorf("results share a slice: %+v and %+v", a[0].Spellings, b[0].Spellings)
	}
	if a[0].Spellings[2].Abs != "/home/u/proj/x/" || a[0].Spellings[2].Origin != OriginCLI {
		t.Errorf("spelling = %+v", a[0].Spellings[2])
	}
	// The same spelling twice stays once.
	c, _ := resolveMounts(a, []MountEntry{me("./x", ModeRO)}, OriginCLI, home, cwd)
	if len(c[0].Spellings) != 3 {
		t.Errorf("duplicate spelling kept: %+v", c[0].Spellings)
	}
}

// A Build does not change the prepared value, also when it merges --mount entries.
func TestBuildKeepsPrepared(t *testing.T) {
	f := pathFixture(t)
	in := f.input()
	p, err := prepareTop([]MountEntry{me("../left/notes", ModeRO)}, nil, nil, nil, "/home/u", "/home/u/proj")
	if err != nil {
		t.Fatal(err)
	}
	p.Mounts[0].Spellings = append(make([]Spelling, 0, 8), p.Mounts[0].Spellings...)
	in.Prepared = p
	in.CLI = []MountEntry{me("~/left/./notes", ModeRO)}
	for i := 0; i < 2; i++ {
		if _, err := Build(in); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(p.Mounts[0].Spellings); n != 1 {
		t.Errorf("Build changed the prepared mount: %d spellings", n)
	}
	// The slice has spare room, but nothing was written there.
	if extra := p.Mounts[0].Spellings[:2][1]; extra != (Spelling{}) {
		t.Errorf("Build wrote into the spare room: %+v", extra)
	}
}

// The file manual/mounts.md quotes these messages, with /home/you for /home/u.
func TestMountPathMessagesAreQuoted(t *testing.T) {
	f := pathFixture(t)
	_, err := f.build(nil, []MountEntry{me("../left/link/../notes", ModeRO)})
	if err == nil {
		t.Fatal("accepted")
	}
	changes := "masen: " + err.Error()
	_, err = f.build(nil, []MountEntry{me("../left/notes/", ModeRO)})
	if err == nil {
		t.Fatal("accepted")
	}
	notDir := "masen: " + err.Error()
	page, rerr := os.ReadFile("../../manual/mounts.md")
	if rerr != nil {
		t.Fatal(rerr)
	}
	for _, got := range []string{changes, notDir} {
		want := strings.ReplaceAll(got, "/home/u/", "/home/you/")
		if !strings.Contains(string(page), want) {
			t.Errorf("manual/mounts.md does not quote %q", want)
		}
	}
}

// noSearch removes the search permission of dir. It skips the test if the
// account can search the directory anyway (for example root).
func noSearch(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o700) })
	if _, err := os.Lstat(dir + "/."); err == nil {
		t.Skip("the account can search a directory without the permission")
	}
}

func TestResolveNeedsSearchPermission(t *testing.T) {
	f := pathFixture(t)
	noSearch(t, f.root+"/home/u/right/sub")
	r := rootFS{f.root}
	for _, in := range []string{"/home/u/right/sub/..", "/home/u/right/sub/."} {
		if _, _, _, err := resolve(r, in); !os.IsPermission(err) {
			t.Errorf("resolve(%s) error %v, want a permission error", in, err)
		}
	}
	// A path that ends at the directory needs no search permission for it.
	if _, _, _, err := resolve(r, "/home/u/right/sub/"); err != nil {
		t.Errorf("resolve with a trailing slash: %v", err)
	}
	if _, _, _, err := resolve(r, "/home/u/right/notes"); err != nil {
		t.Error(err)
	}
}
