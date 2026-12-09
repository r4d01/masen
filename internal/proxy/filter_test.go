package proxy

import (
	"net/netip"
	"testing"

	"github.com/r4d01/masen/internal/spec"
)

func TestBlocked(t *testing.T) {
	refused := []string{
		"0.0.0.0", "0.1.2.3", "::", "127.0.0.1", "127.255.255.254", "::1",
		"10.1.2.3", "172.16.0.1", "172.31.255.255", "192.168.1.1",
		"100.64.0.1", "100.127.255.255", "169.254.169.254", "fe80::1",
		"192.0.0.1", "192.0.2.1", "198.51.100.1", "203.0.113.1", "2001:db8::1",
		"198.18.0.1", "198.19.255.255", "224.0.0.1", "239.1.1.1", "ff02::1",
		"240.0.0.1", "255.255.255.255", "fc00::1", "fd12::1", "fec0::1",
		"100::1", "100::ffff",
		"2001::1", "2001:0:4136:e378:8000:63bf:3fff:fdd2", // Teredo
		"::ffff:127.0.0.1", "::ffff:10.0.0.1", "::ffff:169.254.169.254",
		"64:ff9b::7f00:1", "64:ff9b::a9fe:a9fe", "64:ff9b:1::7f00:1",
		"64:ff9b:1::808:808", "64:ff9b:1:7f00:0:100:808:808", "64:ff9b:1:abcd:1234:5678:9abc:def0",
		"64:ff9b:1:ffff:ffff:ffff:ffff:ffff",
		"2002:7f00:1::1", "2002:a9fe:a9fe::", "2002:0a00:0001::5",
	}
	ok := []string{
		"1.1.1.1", "8.8.8.8", "93.184.216.34", "172.15.255.255", "172.32.0.1",
		"100.63.255.255", "100.128.0.1", "169.253.0.1", "192.0.1.1", "198.17.255.255",
		"198.20.0.1", "223.255.255.255", "11.0.0.1",
		"2606:4700::1111", "2001:4860:4860::8888", "2001:1::1", "100:0:0:1::1",
		"::ffff:8.8.8.8", "64:ff9b::808:808", "2002:0808:0808::1",
		"fbff::1", "fe00::1", "2001:db9::1",
	}
	for _, s := range refused {
		if !blocked(netip.MustParseAddr(s)) {
			t.Errorf("%s should be refused", s)
		}
	}
	for _, s := range ok {
		if blocked(netip.MustParseAddr(s)) {
			t.Errorf("%s should be allowed", s)
		}
	}
}

func entry(t *testing.T, s string) spec.AllowEntry {
	t.Helper()
	e, err := spec.ParseAllow(s)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestAllowedException(t *testing.T) {
	cases := []struct {
		entry, addr string
		want        bool
	}{
		{"127.0.0.1:8080", "127.0.0.1", true},
		{"[::1]:8080", "::1", true},
		{"[::ffff:127.0.0.1]:8080", "127.0.0.1", true},
		{"127.0.0.1:8080", "::ffff:127.0.0.1", true},
		{"127.0.0.1:8080", "127.0.0.2", false},
		{"127.0.0.1:8080", "10.0.0.1", false},
		{"localhost:8080", "127.0.0.1", false},
		{"localhost:8080", "::1", false},
		{"internal.example:80", "10.0.0.5", false},
		{"example.com", "169.254.169.254", false},
		{"example.com", "93.184.216.34", true},
		{"10.0.0.5", "10.0.0.5", true},
		{"[2001::1]:80", "2001::1", false}, // Teredo, even when named
		{"[2002:7f00:1::]:80", "2002:7f00:1::", true},
		{"example.com", "64:ff9b:1:7f00:0:100:808:808", false},
		{"[64:ff9b:1:7f00:0:100:808:808]:80", "64:ff9b:1:7f00:0:100:808:808", true},
		{"[64:ff9b:1:7f00:0:100:808:808]:80", "64:ff9b:1::808:808", false},
		{"[64:ff9b:1::808:808]:80", "64:ff9b:1:7f00:0:100:808:808", false},
		{"example.com", "64:ff9b::808:808", true},
		{"example.com", "64:ff9b::7f00:1", false},
	}
	for _, c := range cases {
		if got := allowed(netip.MustParseAddr(c.addr), entry(t, c.entry)); got != c.want {
			t.Errorf("allowed(%s, %s) = %v, want %v", c.addr, c.entry, got, c.want)
		}
	}
}
