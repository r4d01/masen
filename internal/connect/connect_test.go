package connect

import (
	"bytes"
	"strings"
	"testing"
)

func TestEscape(t *testing.T) {
	if got := escape("ok \x1b[31m\r\xff"); got != `ok \x1b[31m\x0d\xff` {
		t.Fatalf("got %q", got)
	}
}

func TestCheckTarget(t *testing.T) {
	good := [][2]string{{"example.com", "22"}, {"::1", "65535"}, {"10.0.0.1", "1"}}
	for _, g := range good {
		if err := checkTarget(g[0], g[1]); err != nil {
			t.Errorf("%v: %v", g, err)
		}
	}
	bad := [][2]string{{"", "22"}, {"a b", "22"}, {"a\r\nb", "22"}, {"a\x00", "22"}, {"h", "0"}, {"h", "65536"}, {"h", "x"}, {"h", "+22"}, {"h", "+1"}, {"h", "-1"}, {"h", " 1"}, {"h", ""}}
	for _, b := range bad {
		if err := checkTarget(b[0], b[1]); err == nil {
			t.Errorf("%v: expected error", b)
		}
	}
}

func TestRunWrongArgs(t *testing.T) {
	for _, args := range [][]string{{"masen", "__connect"}, {"masen", "__connect", "h"}, {"masen", "__connect", "h", "22", "x"}, {"masen", "__connect", "h", "99999"}} {
		var out, errb bytes.Buffer
		if code := run(args, strings.NewReader(""), &out, &errb, "127.0.0.1:1"); code != 125 {
			t.Errorf("%v: code %d", args, code)
		}
		if !strings.HasPrefix(errb.String(), "masen: ") || !strings.Contains(errb.String(), "usage:") {
			t.Errorf("%v: no usage line: %q", args, errb.String())
		}
	}
}

func TestRunProxyUnreachable(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"masen", "__connect", "h", "22"}, strings.NewReader(""), &out, &errb, "127.0.0.1:1"); code != 1 {
		t.Fatalf("code %d", code)
	}
}
