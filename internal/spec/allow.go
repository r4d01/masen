package spec

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// AllowEntry is one parsed allowlist entry.
//
// Port 0 means the default ports: plain HTTP to 80 and CONNECT to 443.
// An entry with a port permits that port only.
type AllowEntry struct {
	Host string // lower case, no trailing dot; IP literals in canonical form, without brackets
	Port int    // 0 for the default ports
	Raw  string // the entry as written
}

// AllowList is the parsed allowlist.
type AllowList []AllowEntry

// ParseAllow parses "host", "host:port", an IPv4 literal, "[v6]" or
// "[v6]:port". A bare IPv6 address is refused because it can't be told from
// a host with a port; write it in brackets.
func ParseAllow(s string) (AllowEntry, error) {
	e := AllowEntry{Raw: s}
	host, portStr := s, ""
	switch {
	case strings.HasPrefix(s, "["):
		end := strings.Index(s, "]")
		if end < 0 {
			return e, fmt.Errorf("allow entry %q: missing closing bracket", s)
		}
		host = s[1:end]
		rest := s[end+1:]
		if rest != "" {
			if !strings.HasPrefix(rest, ":") {
				return e, fmt.Errorf("allow entry %q: unexpected text after the closing bracket", s)
			}
			portStr = rest[1:]
			if portStr == "" {
				return e, fmt.Errorf("allow entry %q: empty port", s)
			}
		}
		a, err := netip.ParseAddr(host)
		if err == nil && a.Zone() != "" {
			return e, fmt.Errorf("allow entry %q: IPv6 zones like %%eth0 are not allowed", s)
		}
		if err != nil || !a.Is6() {
			return e, fmt.Errorf("allow entry %q: brackets are for IPv6 addresses", s)
		}
		e.Host = a.String()
	case strings.Count(s, ":") > 1:
		return e, fmt.Errorf("allow entry %q: write IPv6 addresses in brackets, like [::1] or [::1]:8080", s)
	default:
		if i := strings.IndexByte(s, ':'); i >= 0 {
			host, portStr = s[:i], s[i+1:]
			if portStr == "" {
				return e, fmt.Errorf("allow entry %q: empty port", s)
			}
		}
		h, err := normalizeHost(host)
		if err != nil {
			return e, fmt.Errorf("allow entry %q: %v", s, err)
		}
		e.Host = h
	}
	if portStr != "" {
		for _, c := range portStr {
			if c < '0' || c > '9' {
				return e, fmt.Errorf("allow entry %q: invalid port %q", s, portStr)
			}
		}
		p, err := strconv.Atoi(portStr)
		if err != nil || p < 1 || p > 65535 || strconv.Itoa(p) != portStr {
			return e, fmt.Errorf("allow entry %q: port must be a number from 1 to 65535 without leading zeros", s)
		}
		e.Port = p
	}
	return e, nil
}

// normalizeHost lower-cases a name, removes one trailing dot and checks it.
// IP literals are returned in canonical form.
func normalizeHost(h string) (string, error) {
	h = strings.TrimSuffix(strings.ToLower(h), ".")
	if h == "" {
		return "", fmt.Errorf("empty host")
	}
	if a, err := netip.ParseAddr(h); err == nil {
		if a.Zone() != "" {
			return "", fmt.Errorf("IP addresses with a zone are not allowed")
		}
		return a.String(), nil
	}
	for _, c := range h {
		ok := c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '.' || c == '_'
		if !ok {
			return "", fmt.Errorf("invalid character %q in host (wildcards are not supported)", c)
		}
	}
	if !isAlnum(h[0]) || !isAlnum(h[len(h)-1]) || strings.Contains(h, "..") {
		return "", fmt.Errorf("a host name starts and ends with a letter or digit and has no empty label")
	}
	return h, nil
}

func isAlnum(c byte) bool { return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' }

// Matches reports whether a request to host:port is permitted by the entry.
// host may be a name or an IP literal, with or without brackets.
func (e AllowEntry) Matches(host string, port int) bool {
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	h, err := normalizeHost(host)
	if err != nil || h != e.Host {
		return false
	}
	if e.Port == 0 {
		return port == 80 || port == 443
	}
	return port == e.Port
}

// Match returns the first entry that permits host:port.
func (l AllowList) Match(host string, port int) (AllowEntry, bool) {
	for _, e := range l {
		if e.Matches(host, port) {
			return e, true
		}
	}
	return AllowEntry{}, false
}

func parseAllowList(in []string) (AllowList, error) {
	var l AllowList
	for _, s := range in {
		e, err := ParseAllow(s)
		if err != nil {
			return nil, err
		}
		l = append(l, e)
	}
	return l, nil
}
