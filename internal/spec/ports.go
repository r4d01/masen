package spec

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// RelayPort is the port of the relay inside the sandbox, which hands every
// connection to the host-side proxy. A program in the sandbox can't use it.
const RelayPort = 3128

// Port is one exposed port: connections to HostPort on Addr reach SandboxPort
// on the sandbox's loopback.
type Port struct {
	Entry       string // as written
	Addr        netip.Addr
	HostPort    uint16
	SandboxPort uint16
	Origin      Origin
}

// Loopback reports whether the host address is a loopback address, so that
// only programs on the host can connect.
func (p Port) Loopback() bool { return p.Addr.Unmap().IsLoopback() }

// ParsePort parses one profile or --port entry, [ADDRESS:][HOSTPORT:]PORT. It
// does no I/O. The Origin is left for the caller to set.
func ParsePort(entry string) (Port, error) {
	addrText, hostText, portText, err := splitPort(entry)
	if err != nil {
		return Port{}, err
	}
	addr, err := parsePortAddr(entry, addrText)
	if err != nil {
		return Port{}, err
	}
	hostText, err = defaultHostPort(entry, addrText, hostText, portText)
	if err != nil {
		return Port{}, err
	}
	host, err := parsePortNumber(entry, hostText)
	if err != nil {
		return Port{}, err
	}
	sandbox, err := parsePortNumber(entry, portText)
	if err != nil {
		return Port{}, err
	}
	if err := checkSandboxPort(entry, sandbox); err != nil {
		return Port{}, err
	}
	return Port{Entry: entry, Addr: addr, HostPort: host, SandboxPort: sandbox}, nil
}

func notEntry(entry string) error {
	return fmt.Errorf("port %q: not a port entry; write [ADDRESS:][HOSTPORT:]PORT, for example 8080:3000", entry)
}

// splitPort cuts the entry into its address (with brackets, if any), host
// port and sandbox port texts. An absent part is empty.
func splitPort(entry string) (addr, host, port string, err error) {
	if strings.HasPrefix(entry, "[") {
		end := strings.Index(entry, "]")
		if end < 0 || !strings.HasPrefix(entry[end+1:], ":") {
			return "", "", "", notEntry(entry)
		}
		parts := strings.Split(entry[end+2:], ":")
		switch len(parts) {
		case 1: // [::1]:3000, no host port
			return entry[:end+1], "", parts[0], nil
		case 2:
			return entry[:end+1], parts[0], parts[1], nil
		}
		return "", "", "", notEntry(entry)
	}
	parts := strings.Split(entry, ":")
	switch len(parts) {
	case 1:
		return "", "", parts[0], nil
	case 2:
		if parts[0] == "" {
			return "", "", "", notEntry(entry)
		}
		return "", parts[0], parts[1], nil
	case 3:
		return parts[0], parts[1], parts[2], nil
	}
	return "", "", "", fmt.Errorf("port %q: write an IPv6 address in brackets, for example [::1]:8080:3000", entry)
}

func parsePortAddr(entry, text string) (netip.Addr, error) {
	if text == "" {
		return netip.MustParseAddr("127.0.0.1"), nil
	}
	bracketed := strings.HasPrefix(text, "[")
	inner := strings.Trim(text, "[]")
	addr, err := netip.ParseAddr(inner)
	if err != nil || addr.Zone() != "" || addr.Is4() == bracketed {
		return netip.Addr{}, fmt.Errorf("port %q: %q is not an IP address; write 127.0.0.1 or [::1]", entry, inner)
	}
	return addr, nil
}

// defaultHostPort returns the host port text, which defaults to the sandbox
// port unless an address was given: then it is required.
func defaultHostPort(entry, addrText, hostText, portText string) (string, error) {
	if hostText != "" {
		return hostText, nil
	}
	if addrText != "" {
		return "", fmt.Errorf("port %q: give the host port, for example %s:%s:%s", entry, addrText, portText, portText)
	}
	return portText, nil
}

func parsePortNumber(entry, text string) (uint16, error) {
	if text == "" || strings.Trim(text, "0123456789") != "" {
		return 0, notEntry(entry)
	}
	n, err := strconv.ParseUint(text, 10, 16)
	if err != nil || n == 0 {
		return 0, fmt.Errorf("port %q: %s is not a port number from 1 to 65535", entry, text)
	}
	return uint16(n), nil
}

func checkSandboxPort(entry string, port uint16) error {
	switch {
	case port < 1024:
		return fmt.Errorf("port %q: programs in the sandbox cannot listen below 1024; let the program listen on 1024 or above and write HOSTPORT:PORT, for example 80:8080", entry)
	case port == RelayPort:
		return fmt.Errorf("port %q: sandbox port %d is taken by masen's relay; let the program listen on another port", entry, RelayPort)
	}
	return nil
}

// parsePorts parses the profile's entries, then the command line's, and
// refuses two entries with the same host port.
func parsePorts(profile, cli []string) ([]Port, error) {
	var out []Port
	first := map[uint16]Port{}
	for _, src := range []struct {
		entries []string
		origin  Origin
	}{{profile, OriginProfile}, {cli, OriginCLI}} {
		for _, e := range src.entries {
			p, err := ParsePort(e)
			if err != nil {
				return nil, err
			}
			p.Origin = src.origin
			if prev, dup := first[p.HostPort]; dup {
				return nil, fmt.Errorf("port %q (%s) and %q (%s) both use host port %d; remove one or choose another host port",
					prev.Entry, prev.Origin, p.Entry, p.Origin, p.HostPort)
			}
			first[p.HostPort] = p
			out = append(out, p)
		}
	}
	return out, nil
}
