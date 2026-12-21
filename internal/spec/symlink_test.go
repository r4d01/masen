package spec

import (
	"strconv"
	"strings"
	"testing"
)

func TestResolve(t *testing.T) {
	f := newFixture(t)
	f.dirs("/a/b", "/data/sub")
	f.files("/data/sub/file")
	f.link("/a/rel", "b/../../data") // relative with ..
	f.link("/a/abs", "/data/sub")    // absolute
	f.link("/c1", "/c2")             // chain of three
	f.link("/c2", "/c3")
	f.link("/c3", "/data/sub/file")
	f.link("/loop1", "/loop2")
	f.link("/loop2", "/loop1")
	f.link("/dangle1", "/dangle2")
	f.link("/dangle2", "/nowhere")
	// h0 -> /data, h1 -> h0, ...: /hN follows N+1 links.
	f.link("/h0", "/data")
	for i := 1; i <= 41; i++ {
		f.link("/h"+strconv.Itoa(i), "/h"+strconv.Itoa(i-1))
	}

	r := rootFS{f.root}
	for _, c := range []struct {
		in, want string
		nlinks   int
	}{
		{"/a/rel/sub", "/data/sub", 1},
		{"/a/abs/file", "/data/sub/file", 1},
		{"/c1", "/data/sub/file", 3},
		{"/h39", "/data", 40}, // the limit
	} {
		got, fi, links, err := resolve(r, c.in)
		if err != nil || got != c.want || fi == nil || len(links) != c.nlinks {
			t.Errorf("resolve(%s) = %q, %d links, %v; want %q, %d", c.in, got, len(links), err, c.want, c.nlinks)
		}
	}
	for _, c := range []struct{ in, want string }{
		{"/loop1", "too many levels"},
		{"/h40", "too many levels"},
		{"/dangle1", "/nowhere does not exist"},
		{"/missing", "/missing does not exist"},
	} {
		if _, _, _, err := resolve(r, c.in); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("resolve(%s) error %v, want %q", c.in, err, c.want)
		}
	}
	// lit is set only for links on the configured path.
	_, _, links, _ := resolve(r, "/a/abs/file")
	if len(links) != 1 || links[0].lit != "/a/abs" || links[0].phys != "/a/abs" {
		t.Errorf("links %+v", links)
	}
	_, _, links, _ = resolve(r, "/c1")
	if len(links) != 3 || links[0].lit != "/c1" || links[1].lit != "" || links[1].phys != "/c2" {
		t.Errorf("links %+v", links)
	}
}

func TestSymlinkChains(t *testing.T) {
	cwdModes := []struct {
		name string
		ents []MountEntry
	}{
		{"rw", nil},
		{"ro", []MountEntry{me(".", ModeRO)}},
		{"overlay", []MountEntry{me(".", ModeOverlay)}},
	}
	refused := []struct {
		name  string
		setup func(f *fixture)
		entry MountEntry
		extra []MountEntry // more project file entries
		words []string
	}{
		{"absolute chain", func(f *fixture) {
			f.link("/home/u/trusted-alias", "/home/u/proj/planted")
			f.link("/home/u/proj/planted", "/home/u/private")
		}, me("~/trusted-alias", ModeRO), nil,
			[]string{`mount "~/trusted-alias"`, "/home/u/proj/planted (reached through /home/u/trusted-alias)", "/home/u/private", "inside the writable directory /home/u/proj", "remove the symlink"}},
		{"relative chain", func(f *fixture) {
			f.link("/home/u/trusted-alias", "../u/proj/planted")
			f.link("/home/u/proj/planted", "../private")
		}, me("~/trusted-alias", ModeRO), nil,
			[]string{"/home/u/proj/planted (reached through /home/u/trusted-alias)", "../private"}},
		{"directory link through a target", func(f *fixture) {
			f.dirs("/home/u/data")
			f.link("/home/u/alias", "/home/u/proj/dirlink")
			f.link("/home/u/proj/dirlink", "/home/u/data")
		}, me("~/alias/sub", ModeRO), nil,
			[]string{"/home/u/proj/dirlink (reached through /home/u/alias/sub)"}},
	}
	for _, c := range cwdModes {
		for _, via := range []string{"project file", "flag"} {
			for _, rc := range refused {
				t.Run(c.name+"/"+via+"/"+rc.name, func(t *testing.T) {
					f := newFixture(t)
					f.dirs("/home/u/private/sub", "/home/u/data/sub")
					rc.setup(f)
					prof := append([]MountEntry{}, c.ents...)
					var cli []MountEntry
					if via == "project file" {
						prof = append(prof, rc.entry)
					} else {
						cli = []MountEntry{rc.entry}
					}
					_, err := f.build(prof, cli)
					wantErr(t, err, rc.words...)
				})
			}
			t.Run(c.name+"/"+via+"/rw mount", func(t *testing.T) {
				f := newFixture(t)
				f.dirs("/home/u/rwdir", "/home/u/private")
				f.link("/home/u/alias", "/home/u/rwdir/planted")
				f.link("/home/u/rwdir/planted", "/home/u/private")
				e := me("~/alias", ModeRO)
				prof := append([]MountEntry{me("~/rwdir", ModeRW)}, c.ents...)
				var cli []MountEntry
				if via == "project file" {
					prof = append(prof, e)
				} else {
					cli = []MountEntry{e}
				}
				_, err := f.build(prof, cli)
				wantErr(t, err, "/home/u/rwdir/planted (reached through /home/u/alias)", "writable directory /home/u/rwdir")
			})
			t.Run(c.name+"/"+via+"/outside chain allowed", func(t *testing.T) {
				f := newFixture(t)
				f.dirs("/home/u/final")
				f.link("/home/u/l1", "/home/u/l2")
				f.link("/home/u/l2", "../u/l3")
				f.link("/home/u/l3", "/home/u/final")
				e := me("~/l1", ModeRO)
				prof := append([]MountEntry{}, c.ents...)
				var cli []MountEntry
				if via == "project file" {
					prof = append(prof, e)
				} else {
					cli = []MountEntry{e}
				}
				s, err := f.build(prof, cli)
				if err != nil {
					t.Fatal(err)
				}
				if m, ok := find(s, "/home/u/l1"); !ok || m.Source != "/home/u/final" || !m.Dir {
					t.Errorf("mount %+v", m)
				}
			})
		}
	}
}

func TestSymlinkChainLoopAndDangling(t *testing.T) {
	f := newFixture(t)
	f.link("/home/u/a", "/home/u/b")
	f.link("/home/u/b", "/home/u/a")
	_, err := f.build([]MountEntry{me("~/a", ModeRO)}, nil)
	wantErr(t, err, `mount "~/a"`, "too many levels")

	f.link("/home/u/d1", "/home/u/d2")
	f.link("/home/u/d2", "/home/u/gone")
	_, err = f.build([]MountEntry{me("~/d1", ModeRO)}, nil)
	wantErr(t, err, `mount "~/d1"`, "/home/u/gone does not exist",
		"create it, or fix the entry with masen --edit")
}
