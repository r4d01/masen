package spec

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// AllowEntry is one parsed allowlist entry.
//
// Port 0 means the default ports: plain HTTP to port 80 and CONNECT to port 443.
// An entry with a port permits only that port.
type AllowEntry struct {
	Host string // lower case, no final dot; an IP literal is in canonical form, without brackets
	Port int    // 0 for the default ports
	Raw  string // the entry as written

	Origin Origin // the source that listed the entry
}

// AllowList is the parsed allowlist.
type AllowList []AllowEntry

// ParseAllow parses "host", "host:port", an IPv4 literal, "[v6]" or
// "[v6]:port". It refuses a bare IPv6 address, because it looks like a host
// with a port. Write the address in brackets.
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

// normalizeHost makes a name lower case, removes one final dot and checks the
// name. It returns an IP literal in canonical form.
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

// Matches reports whether the entry permits a request to host:port.
// The host can be a name or an IP literal, with or without brackets.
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

// parseAllowList parses the allow entries of the sources in order. An entry
// that two sources list stays once, with the origin of the first source.
func parseAllowList(sources []Source) (AllowList, error) {
	var l AllowList
	seen := map[string]bool{}
	for _, src := range sources {
		for _, s := range src.Allow {
			if seen[s] {
				continue
			}
			seen[s] = true
			e, err := ParseAllow(s)
			if err != nil {
				return nil, err
			}
			e.Origin = src.Origin
			l = append(l, e)
		}
	}
	return l, nil
}
