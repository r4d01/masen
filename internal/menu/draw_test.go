package menu

import (
	"strings"
	"testing"
)

const testHint = "Start from (arrows move, Space selects, Enter confirms, Esc cancels):"
const testTitle = "title\n" + testHint

var testRows = []string{"Claude   Claude Code (unverified)", "Codex    Codex CLI (unverified)"}

func TestStateApply(t *testing.T) {
	st := newState(2)
	st.apply(KeyUp, Checkbox)
	if st.cursor != 0 {
		t.Fatal("Up on first row moved")
	}
	st.apply(KeyDown, Checkbox)
	st.apply(KeyDown, Checkbox)
	if st.cursor != 1 {
		t.Fatal("Down on last row moved")
	}
	st.apply(KeySpace, Checkbox)
	if got := st.indexes(); len(got) != 1 || got[0] != 1 {
		t.Fatalf("selected %v", got)
	}
	st.apply(KeySpace, Checkbox)
	if len(st.indexes()) != 0 {
		t.Fatal("Space did not toggle off")
	}
	st.apply(KeySpace, Checkbox)
	st.apply(KeyUp, Checkbox)
	st.apply(KeySpace, Checkbox)
	if got := st.indexes(); len(got) != 2 || got[0] != 0 || got[1] != 1 {
		t.Fatalf("selected %v, want row order", got)
	}
}

func TestStateEmptyRows(t *testing.T) {
	st := newState(0)
	st.apply(KeySpace, Checkbox)
	st.apply(KeyDown, Checkbox)
	st.apply(KeyUp, Checkbox)
}

func TestFrame(t *testing.T) {
	st := newState(2)
	st.apply(KeySpace, Checkbox)
	f := frame(testTitle, testRows, st, frameOpts{mode: Checkbox, width: 80})
	want := "title\x1b[K\r\n" + testHint + "\x1b[K\r\n" +
		"> [x] Claude   Claude Code (unverified)\x1b[K\r\n" +
		"  [ ] Codex    Codex CLI (unverified)\x1b[K\r\n"
	if f != want {
		t.Fatalf("got %q\nwant %q", f, want)
	}
	if strings.Contains(f, "\x1b[7m") {
		t.Fatal("reverse video without colour")
	}
	if g := frame(testTitle, testRows, st, frameOpts{mode: Checkbox, width: 80, redraw: true}); g != "\r\x1b[4A"+want {
		t.Fatalf("redraw %q", g)
	}
}

func TestFrameColor(t *testing.T) {
	st := newState(2)
	f := frame("t", testRows, st, frameOpts{mode: Checkbox, width: 80, color: true})
	if strings.Count(f, "\x1b[7m") != 1 || strings.Count(f, "\x1b[0m") != 1 {
		t.Fatalf("want reverse video on one row: %q", f)
	}
	if !strings.Contains(f, "\x1b[7m> [ ] Claude") {
		t.Fatalf("reverse video not on the cursor row: %q", f)
	}
}

func TestFrameCut(t *testing.T) {
	st := newState(2)
	f := frame("a long title line\nsecond long title line", testRows, st, frameOpts{mode: Checkbox, width: 10})
	for _, l := range strings.Split(strings.TrimSuffix(f, "\r\n"), "\r\n") {
		l = strings.TrimSuffix(l, "\x1b[K")
		if n := len([]rune(l)); n > 9 {
			t.Errorf("line %q has %d columns, max 9", l, n)
		}
	}
	f = frame("title", testRows, st, frameOpts{mode: Checkbox, width: 1, color: true, redraw: true})
	// Width 1: every line is empty (colour codes may wrap an empty line).
	for _, l := range strings.Split(strings.TrimSuffix(f, "\r\n"), "\r\n") {
		l = strings.TrimPrefix(l, "\r\x1b[3A")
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
	e := erase(lines(testTitle, 2))
	if e != "\r\x1b[4A"+strings.Repeat("\x1b[K\n", 4)+"\r\x1b[4A" {
		t.Errorf("erase %q", e)
	}
}

func TestStateSingle(t *testing.T) {
	st := newState(2)
	st.apply(KeySpace, Single)
	if len(st.indexes()) != 0 {
		t.Fatal("Space selected in Single mode")
	}
	if got := st.result(Single); len(got) != 1 || got[0] != 0 {
		t.Fatalf("result %v", got)
	}
	st.apply(KeyDown, Single)
	st.apply(KeyDown, Single)
	st.apply(KeyUp, Single)
	st.apply(KeyDown, Single)
	if got := st.result(Single); len(got) != 1 || got[0] != 1 {
		t.Fatalf("result %v", got)
	}
	if got := st.result(Checkbox); len(got) != 0 {
		t.Fatalf("checkbox result %v", got)
	}
}

func TestFrameSingle(t *testing.T) {
	st := newState(2)
	st.apply(KeyDown, Single)
	f := frame("t", testRows, st, frameOpts{mode: Single, width: 80})
	want := "t\x1b[K\r\n" +
		"  Claude   Claude Code (unverified)\x1b[K\r\n" +
		"> Codex    Codex CLI (unverified)\x1b[K\r\n"
	if f != want {
		t.Fatalf("got %q\nwant %q", f, want)
	}
	c := frame("t", testRows, st, frameOpts{mode: Single, width: 80, color: true, redraw: true})
	if c != "\r\x1b[3At\x1b[K\r\n  Claude   Claude Code (unverified)\x1b[K\r\n\x1b[7m> Codex    Codex CLI (unverified)\x1b[0m\x1b[K\r\n" {
		t.Fatalf("colour redraw %q", c)
	}
}

func TestFrameMultiLineTitleCut(t *testing.T) {
	st := newState(2)
	f := frame("abcdefghij\nklmnopqrst\nuv", testRows, st, frameOpts{mode: Single, width: 6, redraw: true})
	if !strings.HasPrefix(f, "\r\x1b[5A") {
		t.Fatalf("up count: %q", f)
	}
	want := "\r\x1b[5Aabcde\x1b[K\r\nklmno\x1b[K\r\nuv\x1b[K\r\n"
	if !strings.HasPrefix(f, want) {
		t.Fatalf("got %q", f)
	}
	if e := erase(lines("a\nb\nc", 2)); e != "\r\x1b[5A"+strings.Repeat("\x1b[K\n", 5)+"\r\x1b[5A" {
		t.Fatalf("erase %q", e)
	}
}
