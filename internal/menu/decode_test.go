package menu

import (
	"slices"
	"testing"
)

type ev struct {
	b       byte
	timeout bool
}

// run feeds events and returns the keys produced, in order.
func run(evs ...ev) []Key {
	var d Decoder
	var keys []Key
	for _, e := range evs {
		var k Key
		var ok bool
		if e.timeout {
			k, ok = d.Timeout()
		} else {
			k, ok = d.Feed(e.b)
		}
		if ok {
			keys = append(keys, k)
		}
	}
	return keys
}

func bytesEv(s string) []ev {
	var out []ev
	for i := 0; i < len(s); i++ {
		out = append(out, ev{b: s[i]})
	}
	return out
}

func TestDecoderKeyTable(t *testing.T) {
	to := ev{timeout: true}
	tests := []struct {
		name string
		in   []ev
		want []Key
	}{
		{"ESC [ A", bytesEv("\x1b[A"), []Key{KeyUp}},
		{"ESC O A", bytesEv("\x1bOA"), []Key{KeyUp}},
		{"ESC [ B", bytesEv("\x1b[B"), []Key{KeyDown}},
		{"ESC O B", bytesEv("\x1bOB"), []Key{KeyDown}},
		{"space", bytesEv(" "), []Key{KeySpace}},
		{"CR", bytesEv("\r"), []Key{KeyEnter}},
		{"LF", bytesEv("\n"), []Key{KeyEnter}},
		{"lone ESC then timeout", append(bytesEv("\x1b"), to), []Key{KeyEsc}},
		{"Ctrl-C", bytesEv("\x03"), []Key{KeyCancel}},
		{"Ctrl-backslash", bytesEv("\x1c"), []Key{KeyCancel}},
		{"Ctrl-D", bytesEv("\x04"), []Key{KeyCancel}},
		{"ESC [ 1 ; 5 A ignored", bytesEv("\x1b[1;5A"), nil},
		{"ESC [ 2 ~ ignored", bytesEv("\x1b[2~"), nil},
		{"ESC [ H ignored", bytesEv("\x1b[H"), nil},
		{"ESC O P ignored", bytesEv("\x1bOP"), nil},
		{"ESC [ 1 ; 5 A then space", bytesEv("\x1b[1;5A "), []Key{KeySpace}},
		{"other bytes ignored", bytesEv("xyz\x00\x7f"), nil},
		{"ESC x ignored", bytesEv("\x1bx"), nil},
		{"ESC timeout [ A", append(append(bytesEv("\x1b"), to), bytesEv("[A")...), []Key{KeyEsc}},
		{"ESC ESC", bytesEv("\x1b\x1b"), []Key{KeyEsc}},
		{"ESC ESC then [A keeps pending ESC", bytesEv("\x1b\x1b[A"), []Key{KeyEsc, KeyUp}},
		{"timeout in ground", []ev{to}, nil},
		{"timeout after CSI", append(bytesEv("\x1b["), to), nil},
		{"ESC [ CR", bytesEv("\x1b[\r"), []Key{KeyEnter}},
		{"ESC [ Ctrl-C", bytesEv("\x1b[\x03"), []Key{KeyCancel}},
		{"ESC O Ctrl-C", bytesEv("\x1bO\x03"), []Key{KeyCancel}},
		{"ESC O CR", bytesEv("\x1bO\r"), []Key{KeyEnter}},
		{"ESC [ 1 CR", bytesEv("\x1b[1\r"), []Key{KeyEnter}},
		{"ESC [ ESC [ A", bytesEv("\x1b[\x1b[A"), []Key{KeyUp}},
		{"ESC Ctrl-D", bytesEv("\x1b\x04"), []Key{KeyCancel}},
		{"ESC CR", bytesEv("\x1b\r"), []Key{KeyEnter}},
		{"ESC a ignored as a pair", bytesEv("\x1ba"), nil},
		{"two arrows", bytesEv("\x1b[B\x1b[A"), []Key{KeyDown, KeyUp}},
	}
	for _, tc := range tests {
		if got := run(tc.in...); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestDecoderPending(t *testing.T) {
	var d Decoder
	if d.Pending() {
		t.Fatal("pending at start")
	}
	d.Feed(0x1b)
	if !d.Pending() {
		t.Fatal("not pending after ESC")
	}
	d.Feed('[')
	if d.Pending() {
		t.Fatal("pending inside a sequence")
	}
	var e Decoder
	e.Feed(0x1b)
	e.Feed(0x1b)
	if !e.Pending() {
		t.Fatal("second ESC not pending")
	}
}
