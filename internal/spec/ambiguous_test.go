package spec

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// buildFrom builds with the working directory /home/u/proj and the given start directory.
func buildFrom(f *fixture, start string, cli ...MountEntry) error {
	in := f.input()
	in.Start, in.CLI = start, cli
	_, err := Build(in)
	return err
}

func TestAmbiguousMountIsRefused(t *testing.T) {
	f := newFixture(t)
	f.dirs("/home/u/mydata", "/home/u/sub")
	f.link("/home/u/self", ".")
	f.link("/home/u/up", "..")
	f.link("/home/u/tohome", "../u")
	for _, p := range []string{".", "./", "..", "sub/..", "self", "up/u", "tohome", "self/self"} {
		for _, mode := range []Mode{ModeRO, ModeRW, ModeOverlay, ModeHide} {
			err := buildFrom(f, "/home/u", me(p, mode))
			if err == nil {
				t.Errorf("--mount %s:%s accepted", p, mode)
			}
		}
	}
	err := buildFrom(f, "/home/u", me(".", ModeRO))
	wantErr(t, err, `mount "." is the start directory /home/u or contains it, and the working directory is /home/u/proj. `+
		`To set the mode of the working directory, use --workdir PATH:MODE. `+
		`To mount this directory, use its absolute path /home/u`)
}

func TestAmbiguousMountAllowsOtherPaths(t *testing.T) {
	f := newFixture(t)
	f.dirs("/home/u/mydata", "/home/u/other/x")
	for _, p := range []string{"mydata", "other/x/../../mydata", "~", "~/mydata", "/home/u/mydata", "/home/u", "/home/u/"} {
		if err := buildFrom(f, "/home/u", me(p, ModeRO)); err != nil {
			t.Errorf("--mount %s refused: %v", p, err)
		}
	}
	if err := buildFrom(f, "/home/u/other", me("../mydata", ModeRO)); err != nil {
		t.Errorf("--mount ../mydata refused: %v", err)
	}
}

func TestAmbiguousMountNeedsDifferentDirectories(t *testing.T) {
	f := newFixture(t)
	for _, start := range []string{"", "/home/u/proj"} {
		for _, p := range []string{".", "./", "..", "../proj"} {
			if err := buildFrom(f, start, me(p, ModeRO)); err != nil {
				t.Errorf("start %q: --mount %s refused: %v", start, p, err)
			}
		}
	}
}

func TestAmbiguousMountSkipsWorkdirEntryAndProjectFile(t *testing.T) {
	f := newFixture(t)
	f.dirs("/home/u/proj/sub")
	// The --workdir mode is an absolute path, also when the working directory contains the start directory.
	if err := buildFrom(f, "/home/u/proj/sub", me("/home/u/proj", ModeRO)); err != nil {
		t.Errorf("workdir entry refused: %v", err)
	}
	// A relative project file path starts at the working directory.
	in := f.input()
	p, err := prepareTop([]MountEntry{me(".", ModeRO)}, nil, nil, nil, "/home/u", "/home/u/proj")
	if err != nil {
		t.Fatal(err)
	}
	in.Prepared, in.Start = p, "/home/u/proj/sub"
	if _, err := Build(in); err != nil {
		t.Errorf("project file mount refused: %v", err)
	}
}

func TestAmbiguousMountMessageIsQuoted(t *testing.T) {
	f := newFixture(t)
	err := buildFrom(f, "/home/u", me(".", ModeRO))
	if err == nil {
		t.Fatal("accepted")
	}
	page, rerr := os.ReadFile("../../manual/mounts.md")
	if rerr != nil {
		t.Fatal(rerr)
	}
	want := regexp.MustCompile(`/home/u\b`).ReplaceAllString("masen: "+err.Error(), "/home/you")
	if !strings.Contains(string(page), want) {
		t.Errorf("manual/mounts.md does not quote %q", want)
	}
}
