package escape

import "testing"

func TestString(t *testing.T) {
	for in, want := range map[string]string{
		"plain/päth":      "plain/päth",
		"a\x1b[31mb":      `a\x1b[31mb`,
		"a\rb\nc\td":      `a\x0db\x0ac\x09d`,
		"a\u202eb":        `a\u{202e}b`,
		"a\u200bb":        `a\u{200b}b`,
		"a\u0085b":        `a\u{85}b`,
		"a\xffb":          `a\xffb`,
		`back\slash`:      `back\\slash`,
		"del\x7f":         `del\x7f`,
		"\xe2\x82":        `\xe2\x82`,
		"a\u2028b\u2029c": `a\u{2028}b\u{2029}c`,
		"a\u2066b\ufeffc": `a\u{2066}b\u{feff}c`,
		"日本":              "日本",
	} {
		if got := String(in); got != want {
			t.Errorf("String(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStringHasNoLineBreak(t *testing.T) {
	got := String("a\nb\rc\u2028d\u2029e\u0085f\vg\fh")
	for _, r := range got {
		if r == '\n' || r == '\r' || r == '\u2028' || r == '\u2029' || r == '\u0085' || r == '\v' || r == '\f' {
			t.Fatalf("line break in %q", got)
		}
	}
}
