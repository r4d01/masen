package bwrap

import (
	"bytes"
	"strings"
	"testing"
)

func TestDropIncludes(t *testing.T) {
	const d = "# masen: dropped: "
	long := strings.Repeat("x", 100<<10)
	cases := []struct{ name, in, want string }{
		{"Include", "Include /a/*.conf\n", d + "Include /a/*.conf\n"},
		{"lower", "include /a\n", d + "include /a\n"},
		{"upper", "INCLUDE /a\n", d + "INCLUDE /a\n"},
		{"spaces", "   Include /a\n", d + "   Include /a\n"},
		{"tab", "\tInclude\t/a\n", d + "\tInclude\t/a\n"},
		{"equals", "Include=/a\n", d + "Include=/a\n"},
		{"in Host", "Host x\n  Include /a\n  User u\n", "Host x\n" + d + "  Include /a\n  User u\n"},
		{"in Match", "Match all\n\tInclude /a\n", "Match all\n" + d + "\tInclude /a\n"},
		{"no newline", "Include /a", d + "Include /a"},
		{"crlf", "Include /a\r\n", d + "Include /a\r\n"},
		{"IncludeFoo", "IncludeFoo bar\n", "IncludeFoo bar\n"},
		{"commented", "# Include /a\n", "# Include /a\n"},
		{"other", "Host *\n  SendEnv LANG\n\n", "Host *\n  SendEnv LANG\n\n"},
		{"long line", long + "\n", long + "\n"},
		{"long include", "Include " + long + "\n", d + "Include " + long + "\n"},
		{"empty", "", ""},
	}
	for _, c := range cases {
		var out bytes.Buffer
		if err := dropIncludes(&out, strings.NewReader(c.in)); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if out.String() != c.want {
			t.Errorf("%s: got %.80q, want %.80q", c.name, out.String(), c.want)
		}
	}
}

func TestGeneratedConfigHeadFirst(t *testing.T) {
	var out bytes.Buffer
	out.WriteString(sshConfigHead)
	dropIncludes(&out, strings.NewReader("Include /a\n"))
	if !strings.HasPrefix(out.String(), "Host *\n  ProxyCommand ") {
		t.Errorf("masen block not first: %q", out.String())
	}
}
