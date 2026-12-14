package profile

import (
	"testing"
)

func TestImportText(t *testing.T) {
	const cwd = "/home/you/src/myproject"
	const claude = "-home-you-src-myproject"
	first := "# masen profile for " + cwd + "\n"
	tests := []struct{ name, in, want string }{
		{"no variables", "mounts:\n  - ~/x: ro\n", first + "mounts:\n  - ~/x: ro\n"},
		{"empty template", "", first},
		{"no final newline", "a: b", first + "a: b"},
		{"keys values quotes comments",
			"${masen.WorkingDirectory}: ro\nk: ${masen.WorkingDirectory}\nd: \"${masen.WorkingDirectory}\"\ns: '${masen.ClaudeCodeEscapedWorkingDirectoryPath}'\n# ${masen.WorkingDirectory}\n",
			first + cwd + ": ro\nk: " + cwd + "\nd: \"" + cwd + "\"\ns: '" + claude + "'\n# " + cwd + "\n"},
		{"several on one line", "${masen.WorkingDirectory} ${masen.ClaudeCodeEscapedWorkingDirectoryPath}${masen.WorkingDirectory}\n",
			first + cwd + " " + claude + cwd + "\n"},
		{"left alone", "${HOME} $masen.X ${ masen.X} ${MASEN.X} ${masen\n",
			first + "${HOME} $masen.X ${ masen.X} ${MASEN.X} ${masen\n"},
		{"crlf kept", "a: ${masen.WorkingDirectory}\r\n", first + "a: " + cwd + "\r\n"},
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
		})
	}
}

func TestImportTextErrors(t *testing.T) {
	const known = "known: ${masen.WorkingDirectory}, ${masen.ClaudeCodeEscapedWorkingDirectoryPath}"
	tests := []struct{ name, in, want string }{
		{"unknown", "a: b\nc: ${masen.Foo}\n", "line 2: unknown variable ${masen.Foo}; " + known},
		{"wrong case", "${masen.workingDirectory}\n", "line 1: unknown variable ${masen.workingDirectory}; " + known},
		{"nested", "\n\n${masen.${masen.WorkingDirectory}}\n", "line 3: unknown variable ${masen.${masen.WorkingDirectory}; " + known},
		{"unclosed", "a: 1\nb: ${masen.WorkingDirectory\nc: }\n", "line 2: ${masen. is not closed with } on the same line"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ImportText([]byte(tt.in), "/a")
			if err == nil || err.Error() != tt.want {
				t.Errorf("got %v, want %q", err, tt.want)
			}
		})
	}
}

func TestImportTextControlCharacters(t *testing.T) {
	for _, c := range []string{"\n", "\r", "\t"} {
		cwd := "/a" + c + "b"
		_, err := ImportText([]byte("x: 1\n"), cwd)
		want := "--import does not work in " + cwd + ": its path contains a control character; rename the folder"
		if err == nil || err.Error() != want {
			t.Errorf("%q: got %v", c, err)
		}
	}
}

func TestImportTextPunctuation(t *testing.T) {
	for _, c := range []string{`"`, `'`, `\`, `#`, `:`, `,`, `[`, `]`, `{`, `}`} {
		cwd := "/a" + c + "b"
		_, err := ImportText([]byte("\n${masen.WorkingDirectory}\n"), cwd)
		want := "line 2: cannot expand ${masen.WorkingDirectory}: the folder path contains \"" + c +
			"\", which YAML can read differently; rename the folder or use a template without ${masen.WorkingDirectory}"
		if err == nil || err.Error() != want {
			t.Errorf("%s: got %v, want %s", c, err, want)
		}
		got, err := ImportText([]byte("k: ${masen.ClaudeCodeEscapedWorkingDirectoryPath}\n"), cwd)
		if err != nil || string(got) != "# masen profile for "+cwd+"\nk: -a-b\n" {
			t.Errorf("%s with Claude variable: %q, %v", c, got, err)
		}
	}
}

func TestExpandDoesNotRescan(t *testing.T) {
	got, err := expand([]byte("a ${masen.X} b ${masen.X}\n"), func(string, int) (string, error) {
		return "${masen.Y}", nil
	})
	if err != nil || string(got) != "a ${masen.Y} b ${masen.Y}\n" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestClaudeName(t *testing.T) {
	for in, want := range map[string]string{
		"/home/you/src/myproject": "-home-you-src-myproject",
		"/a/my_project.v2":        "-a-my-project-v2",
		"/a/b c":                  "-a-b-c",
		"/a/é":                    "-a--",
		"/a/日本":                   "-a---",
		"/a/B9":                   "-a-B9",
	} {
		if got := claudeName(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
