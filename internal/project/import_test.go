package project

import (
	"fmt"
	"strings"
	"testing"
)

func TestImportText(t *testing.T) {
	const cwd = "/home/you/src/myproject"
	first := "# masen project file for " + cwd + "\n"
	tests := []struct{ name, in, want string }{
		{"no variables", "mounts:\n  ~/x: ro\n", first + "mounts:\n  ~/x: ro\n"},
		{"empty template", "", first},
		{"no final newline", "a: b", first + "a: b"},
		{"variables stay", "${masen.WorkingDirectory}: ro\n${masen.Foo}\n", first + "${masen.WorkingDirectory}: ro\n${masen.Foo}\n"},
		{"old header is replaced", "# masen project file for /other\na: 1\n", first + "a: 1\n"},
		{"old header alone", "# masen project file for /other", first},
		{"other comment is kept", "# masen project file\na: 1\n", first + "# masen project file\na: 1\n"},
		{"header below the first line is kept", "a: 1\n# masen project file for /other\n", first + "a: 1\n# masen project file for /other\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ImportText([]byte(tt.in), cwd)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			again, err := ImportText(got, cwd)
			if err != nil || string(again) != string(got) {
				t.Errorf("a second import gives %q, %v", again, err)
			}
		})
	}
}

func TestImportTextLineEndings(t *testing.T) {
	const cwd = "/home/you/src/myproject"
	const bom = "\uFEFF"
	header := "# masen project file for " + cwd
	for _, end := range []string{"\n", "\r", "\r\n", "\u0085", "\u2028", "\u2029"} {
		for _, mark := range []string{"", bom} {
			body := "mounts: {\".\": ro}" + end + "x: 1\r\ny: 2\n"
			cases := map[string]struct{ in, want string }{
				"header and body": {mark + "# masen project file for /old" + end + body, mark + header + end + body},
				"header only":     {mark + "# masen project file for /old" + end, mark + header + end},
			}
			for name, c := range cases {
				t.Run(fmt.Sprintf("%q %q %s", end, mark, name), func(t *testing.T) {
					checkImport(t, c.in, c.want)
				})
			}
		}
	}
	t.Run("marked template without a header", func(t *testing.T) {
		checkImport(t, bom+"a: 1\r", bom+header+"\n"+"a: 1\r")
	})
	t.Run("header without a line ending", func(t *testing.T) {
		checkImport(t, bom+"# masen project file for /old", bom+header+"\n")
	})
}

// checkImport imports in, compares the result with want and imports the result
// again, which must change nothing.
func checkImport(t *testing.T, in, want string) {
	t.Helper()
	const cwd = "/home/you/src/myproject"
	got, err := ImportText([]byte(in), cwd)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	again, err := ImportText(got, cwd)
	if err != nil || string(again) != string(got) {
		t.Errorf("a second import gives %q, %v", again, err)
	}
	if n := strings.Count(string(got), "# masen project file for "); n != 1 {
		t.Errorf("%d headers in %q", n, got)
	}
}

func TestImportTextControlCharacters(t *testing.T) {
	for _, c := range []string{"\n", "\r", "\t", "\u0085", "\u2028", "\u2029"} {
		cwd := "/a" + c + "b"
		_, err := ImportText([]byte("x: 1\n"), cwd)
		want := "--import does not work in " + cwd + ": its path contains a control character or a line separator; rename the directory"
		if err == nil || err.Error() != want {
			t.Errorf("%q: got %v", c, err)
		}
	}
}

func TestImportTextRefusesMixedEncodings(t *testing.T) {
	const utf16Message = "--import needs UTF-8 text. Convert the UTF-16 source first"
	const pathMessage = "--import needs a UTF-8 working directory path"
	tests := []struct{ name, in, cwd, want string }{
		{"UTF-16 little endian", "\xff\xfea\x00", "/work", utf16Message},
		{"UTF-16 big endian", "\xfe\xff\x00a", "/work", utf16Message},
		{"path with byte 0xff", "a: 1\n", "/work/\xff", pathMessage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ImportText([]byte(tt.in), tt.cwd)
			if err == nil || err.Error() != tt.want || got != nil {
				t.Errorf("got %q, %v; want the error %q", got, err, tt.want)
			}
		})
	}
}

func TestImportTextKeepsUTF8ByteOrderMark(t *testing.T) {
	got, err := ImportText([]byte("\uFEFFa: 1\n"), "/work")
	if err != nil {
		t.Fatal(err)
	}
	if want := "\uFEFF# masen project file for /work\na: 1\n"; string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
