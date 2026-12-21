package proxy

import (
	"net/netip"

	"github.com/r4d01/masen/internal/spec"
)

func prefixes(ss ...string) []netip.Prefix {
	var out []netip.Prefix
	for _, s := range ss {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}

var blockedV4 = prefixes(
	"0.0.0.0/8", "127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16",
	"100.64.0.0/10", "169.254.0.0/16", "192.0.0.0/24", "192.0.2.0/24",
	"198.51.100.0/24", "203.0.113.0/24", "198.18.0.0/15", "224.0.0.0/4",
	"240.0.0.0/4", "255.255.255.255/32",
)

var blockedV6 = prefixes(
	"::/128", "::1/128", "fe80::/10", "2001:db8::/32", "ff00::/8", "fc00::/7",
	"fec0::/10", "100::/64",
)

var (
	teredo    = netip.MustParsePrefix("2001::/32")
	nat64     = netip.MustParsePrefix("64:ff9b::/96")
	nat64Loc  = netip.MustParsePrefix("64:ff9b:1::/48")
	sixToFour = netip.MustParsePrefix("2002::/16")
)

func inAny(a netip.Addr, ps []netip.Prefix) bool {
	for _, p := range ps {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// blocked reports whether the address is in a refused range. An IPv6 address
// that embeds an IPv4 address is refused if the embedded address is refused.
func blocked(a netip.Addr) bool {
	a = a.WithZone("").Unmap()
	if a.Is4() {
		return inAny(a, blockedV4)
	}
	if teredo.Contains(a) {
		return true
	}
	b := a.As16()
	switch {
	case nat64Loc.Contains(a):
		// Local-use NAT64 (RFC 8215): the local network chooses the prefix
		// length (/48 to /96), so the embedded IPv4 address cannot be read
		// reliably. 64:ff9b:1:7f00:0:100:808:808 is 8.8.8.8 when read as /96
		// but 127.0.0.1 when read as /48. The whole /48 is refused. Only an
		// equal IP-literal entry lifts it (see allowed).
		return true
	case nat64.Contains(a):
		// Well-known prefix (RFC 6052): always the /96 encoding.
		return blocked(netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]}))
	case sixToFour.Contains(a):
		return blocked(netip.AddrFrom4([4]byte{b[2], b[3], b[4], b[5]}))
	}
	return inAny(a, blockedV6)
}

// allowed reports whether a can be dialled for the matched entry e. The filter
// is lifted only if e is an IP literal equal to a, and never for Teredo.
func allowed(a netip.Addr, e spec.AllowEntry) bool {
	a = a.WithZone("").Unmap()
	if a.Is6() && teredo.Contains(a) {
		return false
	}
	if !blocked(a) {
		return true
	}
	lit, err := netip.ParseAddr(e.Host)
	return err == nil && lit.Unmap() == a
}
