package project

import (
	"fmt"
	"strings"
	"unicode"
)

const (
	headerPrefix  = "# masen project file for "
	byteOrderMark = "\uFEFF"
)

// lineEnds holds the characters that end a line of a YAML comment.
const lineEnds = "\r\n\u0085\u2028\u2029"

// ImportText returns the template with the first line "# masen project file for
// <physicalCwd>". It replaces only the text of a first line that starts with
// "# masen project file for ". A byte order mark at the start, the line ending
// and all bytes after it stay as they are. The variables stay as written.
// ImportText does not parse the text as YAML, because the save checks it.
func ImportText(template []byte, physicalCwd string) ([]byte, error) {
	if strings.IndexFunc(physicalCwd, isLineBreakOrControl) >= 0 {
		return nil, fmt.Errorf("--import does not work in %s: its path contains a control character or a line separator; rename the directory", physicalCwd)
	}
	body, hasMark := strings.CutPrefix(string(template), byteOrderMark)
	header := headerPrefix + physicalCwd
	if hasMark {
		header = byteOrderMark + header
	}
	if strings.HasPrefix(body, headerPrefix) {
		if i := strings.IndexAny(body, lineEnds); i >= 0 {
			return []byte(header + body[i:]), nil
		}
		body = ""
	}
	return []byte(header + "\n" + body), nil
}

// isLineBreakOrControl reports whether r is a control character or a character
// that ends a YAML comment. U+2028 and U+2029 are the second kind: they are not
// control characters.
func isLineBreakOrControl(r rune) bool {
	return unicode.IsControl(r) || r == '\u2028' || r == '\u2029'
}
