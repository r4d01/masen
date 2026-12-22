// Package escape makes text safe to print on a terminal.
package escape

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// String makes s safe to print on a terminal. Printable runes stay. ASCII
// control bytes and invalid UTF-8 bytes become \xNN. Other non-printable or
// format runes (U+202E, U+200B, C1 controls, ...) become \u{...}. The backslash
// becomes \\, so the output is not ambiguous. The result has no line break.
func String(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && n <= 1:
			fmt.Fprintf(&b, `\x%02x`, s[i])
		case r == '\\':
			b.WriteString(`\\`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, r)
		case !unicode.IsPrint(r):
			fmt.Fprintf(&b, `\u{%x}`, r)
		default:
			b.WriteString(s[i : i+n])
		}
		i += n
	}
	return b.String()
}
