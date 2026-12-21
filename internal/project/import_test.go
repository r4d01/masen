package project

import (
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

func TestImportTextControlCharacters(t *testing.T) {
	for _, c := range []string{"\n", "\r", "\t"} {
		cwd := "/a" + c + "b"
		_, err := ImportText([]byte("x: 1\n"), cwd)
		want := "--import does not work in " + cwd + ": its path contains a control character; rename the directory"
		if err == nil || err.Error() != want {
			t.Errorf("%q: got %v", c, err)
		}
	}
}
