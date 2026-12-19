package spec

import "testing"

func TestParseAllow(t *testing.T) {
	good := []struct {
		in   string
		host string
		port int
	}{
		{"example.com", "example.com", 0},
		{"Example.COM.", "example.com", 0},
		{"example.com:8443", "example.com", 8443},
		{"10.0.0.1", "10.0.0.1", 0},
		{"10.0.0.1:8080", "10.0.0.1", 8080},
		{"[::1]", "::1", 0},
		{"[::1]:8080", "::1", 8080},
		{"[2001:DB8::1]:443", "2001:db8::1", 443},
		{"host_name-1.example", "host_name-1.example", 0},
	}
	for _, c := range good {
		e, err := ParseAllow(c.in)
		if err != nil {
			t.Errorf("%q: %v", c.in, err)
			continue
		}
		if e.Host != c.host || e.Port != c.port {
			t.Errorf("%q: got %q %d, want %q %d", c.in, e.Host, e.Port, c.host, c.port)
		}
	}
	bad := []string{"", ":80", ".", "example.com:", "example.com:0", "example.com:65536", "example.com:x",
		"example.com:-1", "::1", "2001:db8::1", "[::1", "[::1]x", "[::1]:", "[10.0.0.1]", "[example.com]",
		"*.example.com", "a b", "a/b", "http://example.com", "a..b", "[fe80::1%eth0]"}
	for _, in := range bad {
		if e, err := ParseAllow(in); err == nil {
			t.Errorf("%q: accepted as %+v", in, e)
		}
	}
}

func TestAllowMatch(t *testing.T) {
	m := func(entry, host string, port int) bool {
		e, err := ParseAllow(entry)
		if err != nil {
			t.Fatal(err)
		}
		return e.Matches(host, port)
	}
	cases := []struct {
		entry, host string
		port        int
		want        bool
	}{
		{"example.com", "example.com", 443, true},
		{"example.com", "example.com", 80, true},
		{"example.com", "EXAMPLE.com.", 443, true},
		{"example.com", "example.com", 8080, false},
		{"example.com", "www.example.com", 443, false},
		{"example.com", "example.org", 443, false},
		{"example.com:8443", "example.com", 8443, true},
		{"example.com:8443", "example.com", 443, false},
		{"example.com:8443", "example.com", 80, false},
		{"10.0.0.1", "10.0.0.1", 443, true},
		{"10.0.0.1", "10.0.0.2", 443, false},
		{"[::1]:8080", "::1", 8080, true},
		{"[::1]:8080", "[::1]", 8080, true},
		{"[::1]:8080", "0:0:0:0:0:0:0:1", 8080, true},
		{"[::1]:8080", "::1", 80, false},
		{"example.com", "", 443, false},
	}
	for _, c := range cases {
		if got := m(c.entry, c.host, c.port); got != c.want {
			t.Errorf("%s vs %s:%d = %v, want %v", c.entry, c.host, c.port, got, c.want)
		}
	}
}

func TestAllowListMatch(t *testing.T) {
	l, err := parseAllowList([]string{"a.example", "b.example:9000"})
	if err != nil {
		t.Fatal(err)
	}
	if e, ok := l.Match("b.example", 9000); !ok || e.Raw != "b.example:9000" {
		t.Errorf("got %+v %v", e, ok)
	}
	if _, ok := l.Match("c.example", 443); ok {
		t.Error("unlisted host matched")
	}
	if _, err := parseAllowList([]string{"ok", "bad:0"}); err == nil {
		t.Error("bad entry accepted")
	}
}

func TestParseAllowStrictHosts(t *testing.T) {
	for _, in := range []string{"a..b", "-a.com", "a-", "_a.com", "a.com:080", "a.com..", "[fe80::1%eth0]"} {
		if _, err := ParseAllow(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
	for _, in := range []string{"a_b.com", "a-.com", "A.COM."} {
		if _, err := ParseAllow(in); err != nil {
			t.Errorf("%q refused: %v", in, err)
		}
	}
}

func TestCheckEnvName(t *testing.T) {
	if err := CheckEnvName("A_1"); err != nil {
		t.Error(err)
	}
	if err := CheckEnvName("1A"); err == nil {
		t.Error("1A accepted")
	}
}
