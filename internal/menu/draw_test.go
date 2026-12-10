package menu

import (
	"strings"
	"testing"
)

var testRows = []string{"Claude   Claude Code (unverified)", "Codex    Codex CLI (unverified)"}

func TestStateApply(t *testing.T) {
	st := newState(2)
	st.apply(KeyUp)
	if st.cursor != 0 {
		t.Fatal("Up on first row moved")
	}
	st.apply(KeyDown)
	st.apply(KeyDown)
	if st.cursor != 1 {
		t.Fatal("Down on last row moved")
	}
	st.apply(KeySpace)
	if got := st.indexes(); len(got) != 1 || got[0] != 1 {
		t.Fatalf("selected %v", got)
	}
	st.apply(KeySpace)
	if len(st.indexes()) != 0 {
		t.Fatal("Space did not toggle off")
	}
	st.apply(KeySpace)
	st.apply(KeyUp)
	st.apply(KeySpace)
	if got := st.indexes(); len(got) != 2 || got[0] != 0 || got[1] != 1 {
		t.Fatalf("selected %v, want row order", got)
	}
}

func TestStateEmptyRows(t *testing.T) {
	st := newState(0)
	st.apply(KeySpace)
	st.apply(KeyDown)
	st.apply(KeyUp)
}

func TestFrame(t *testing.T) {
	st := newState(2)
	st.apply(KeySpace)
	f := frame("title", testRows, st, 80, false, true)
	want := "title\x1b[K\r\n" + hint + "\x1b[K\r\n" +
		"> [x] Claude   Claude Code (unverified)\x1b[K\r\n" +
		"  [ ] Codex    Codex CLI (unverified)\x1b[K\r\n"
	if f != want {
		t.Fatalf("got %q\nwant %q", f, want)
	}
	if strings.Contains(f, "\x1b[7m") {
		t.Fatal("reverse video without colour")
	}
	if g := frame("title", testRows, st, 80, false, false); g != "\r\x1b[4A"+want {
		t.Fatalf("redraw %q", g)
	}
}

func TestFrameColor(t *testing.T) {
	st := newState(2)
	f := frame("t", testRows, st, 80, true, true)
	if strings.Count(f, "\x1b[7m") != 1 || strings.Count(f, "\x1b[0m") != 1 {
		t.Fatalf("want reverse video on one row: %q", f)
	}
	if !strings.Contains(f, "\x1b[7m> [ ] Claude") {
		t.Fatalf("reverse video not on the cursor row: %q", f)
	}
}

func TestFrameCut(t *testing.T) {
	st := newState(2)
	f := frame("a long title line", testRows, st, 10, false, true)
	for _, l := range strings.Split(strings.TrimSuffix(f, "\r\n"), "\r\n") {
		l = strings.TrimSuffix(l, "\x1b[K")
		if n := len([]rune(l)); n > 9 {
			t.Errorf("line %q has %d columns, max 9", l, n)
		}
	}
	f = frame("title", testRows, st, 1, true, false)
	// Width 1: every line is empty (colour codes may wrap an empty line).
	for _, l := range strings.Split(strings.TrimSuffix(f, "\r\n"), "\r\n") {
		l = strings.TrimPrefix(l, "\r\x1b[4A")
		l = strings.NewReplacer("\x1b[7m", "", "\x1b[0m", "", "\x1b[K", "").Replace(l)
		if l != "" {
			t.Errorf("width 1: line %q not empty", l)
		}
	}
}

func TestCut(t *testing.T) {
	if got := cut("héllo wörld", 6); got != "héll" {
		t.Errorf("got %q", got)
	}
	if cut("abc", 0) != "" || cut("abc", -3) != "" {
		t.Error("non-positive width")
	}
	if cut("abc", 4) != "abc" {
		t.Error("short line changed")
	}
	cols := func(s string) (n int) {
		for _, r := range s {
			if r >= 0x20 && r <= 0x7e {
				n++
			} else {
				n += 2
			}
		}
		return
	}
	for _, line := range []string{"日本語のタイトルです", "éééééééééé", "ab日本cd語"} {
		for _, w := range []int{1, 2, 3, 4, 10} {
			got := cut(line, w)
			if !strings.HasPrefix(line, got) || cols(got) > w-1 {
				t.Errorf("cut(%q, %d) = %q (%d columns)", line, w, got, cols(got))
			}
		}
	}
	if got := cut("日本語", 6); got != "日本" {
		t.Errorf("got %q", got)
	}
}

func TestEraseOnlyAllowedSequences(t *testing.T) {
	e := erase(2)
	if e != "\r\x1b[4A"+strings.Repeat("\x1b[K\n", 4)+"\r\x1b[4A" {
		t.Errorf("erase %q", e)
	}
}
