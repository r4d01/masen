package project

import (
	"slices"
	"strings"
	"testing"

	"github.com/r4d01/masen/internal/spec"
)

const testHome = "/home/you"

func TestWorkingDirectoryExpandsInMountPaths(t *testing.T) {
	const tmpl = "mounts:\n" +
		"  ${masen.WorkingDirectory}: rw   # ${masen.WorkingDirectory}\n" +
		"  \"${masen.WorkingDirectory}/d\": ro\n" +
		"  '${masen.WorkingDirectory}/s': ro\n" +
		"# ${masen.WorkingDirectory}\n"
	directories := []string{
		"/home/you/src/myproject", "/home/you/my project", "/home/you/a_b", "/home/you/a.b",
		"/home/you/a-b", "/home/you/a+b", "/home/you/ünï-プロジェクト",
		"/home/you/a#b", "/home/you/a:b", `/home/you/a"b`, "/home/you/a'b", `/home/you/a\b`,
		"/home/you/a,b", "/home/you/[a]{b}",
	}
	for _, directory := range directories {
		t.Run(directory, func(t *testing.T) {
			text, err := ImportText([]byte(tmpl), directory)
			if err != nil {
				t.Fatal(err)
			}
			p, err := Parse(text, Variables{WorkingDir: directory})
			if err != nil {
				t.Fatalf("Parse: %v\n%s", err, text)
			}
			want := Mounts{{Path: directory, Mode: spec.ModeRW}, {Path: directory + "/d", Mode: spec.ModeRO}, {Path: directory + "/s", Mode: spec.ModeRO}}
			if !slices.Equal(p.Mounts, want) {
				t.Errorf("mounts = %v, want %v", p.Mounts, want)
			}
			if !strings.Contains(string(text), "${masen.WorkingDirectory}") {
				t.Errorf("the text lost its variables:\n%s", text)
			}
		})
	}
}

func TestMountsRefusedForWorkDir(t *testing.T) {
	for _, text := range []string{"mounts: {x: ro, ./x: rw}\n", "mounts: {/proc: ro}\n"} {
		p, err := Parse([]byte(text), Variables{})
		if err != nil {
			t.Fatalf("Parse %q: %v", text, err)
		}
		if _, err := prepareTop(Grants{Mounts: p.Mounts}, testHome, "/home/you/src/myproject"); err == nil {
			t.Errorf("%q was accepted", text)
		}
	}
}

func TestNullValues(t *testing.T) {
	vars := Variables{WorkingDir: "/w", UserID: 1000}
	for _, text := range []string{"mounts: null\n", "mounts: ~\n", "profiles: null\n", "entrypoints: null\n"} {
		f, err := Parse([]byte(text), vars)
		if err != nil {
			t.Errorf("%q: %v", text, err)
			continue
		}
		if len(f.Mounts)+len(f.Profiles)+len(f.Entrypoints) != 0 {
			t.Errorf("%q: got %+v, want nothing", text, f)
		}
	}
	f, err := Parse([]byte("mounts:\n  \".\": null\n"), vars)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Mounts) != 1 || f.Mounts[0].Mode != spec.ModeRO {
		t.Errorf("mounts = %+v, want one ro mount", f.Mounts)
	}
}
