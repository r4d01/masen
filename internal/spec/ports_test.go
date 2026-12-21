package spec

import (
	"slices"
	"strings"
	"testing"
)

const forms = `; write PORT, HOSTPORT:PORT or ADDRESS:HOSTPORT:PORT, for example 3000, 8080:3000, 127.0.0.1:8080:3000 or [::1]:8080:3000`

func TestParsePort(t *testing.T) {
	ok := []struct {
		entry      string
		addr       string
		host, port uint16
		loopback   bool
	}{
		{"3000", "127.0.0.1", 3000, 3000, true},
		{"8080:3000", "127.0.0.1", 8080, 3000, true},
		{"80:8080", "127.0.0.1", 80, 8080, true},
		{"127.0.0.2:3000:3000", "127.0.0.2", 3000, 3000, true},
		{"0.0.0.0:8443:8443", "0.0.0.0", 8443, 8443, false},
		{"192.168.1.5:80:8080", "192.168.1.5", 80, 8080, false},
		{"[::1]:8080:3000", "::1", 8080, 3000, true},
		{"[::]:8080:3000", "::", 8080, 3000, false},
		{"[::ffff:127.0.0.1]:1:1024", "::ffff:127.0.0.1", 1, 1024, true},
		{"65535:65535", "127.0.0.1", 65535, 65535, true},
	}
	for _, c := range ok {
		p, err := ParsePort(c.entry)
		if err != nil {
			t.Errorf("%q: %v", c.entry, err)
			continue
		}
		if p.Entry != c.entry || p.Addr.String() != c.addr || p.HostPort != c.host || p.SandboxPort != c.port || p.Loopback() != c.loopback {
			t.Errorf("%q: got %+v loopback %v", c.entry, p, p.Loopback())
		}
	}
	bad := []struct{ entry, want string }{
		{"abc", `port "abc": "abc" is not a port number` + forms},
		{"", `port "": not a port entry` + forms},
		{":3000", `port ":3000": not a port entry` + forms},
		{"8080:", `port "8080:": not a port entry` + forms},
		{"+3000", `port "+3000": "+3000" is not a port number` + forms},
		{"[::1", `port "[::1": not a port entry` + forms},
		{"::3000", `port "::3000": not a port entry` + forms},
		{"127.0.0.1]:8080:3000", `port "127.0.0.1]:8080:3000": "127.0.0.1]" is not an IP address (write IPv6 in brackets)` + forms},
		{"[[::1]:8080:3000", `port "[[::1]:8080:3000": "[::1" is not an IP address (write IPv6 in brackets)` + forms},
		{"[::1]]:8080:3000", `port "[::1]]:8080:3000": not a port entry` + forms},
		{"127.0.0.1::3000", `port "127.0.0.1::3000": not a port entry` + forms},
		{"127.0.0.1:3000", `port "127.0.0.1:3000": "127.0.0.1" is not a port number` + forms},
		{"[::1]:3000", `port "[::1]:3000": not a port entry` + forms},
		{"::1:8080:3000", `port "::1:8080:3000": not a port entry` + forms},
		{"70000", `port "70000": 70000 is not a port number from 1 to 65535`},
		{"0:3000", `port "0:3000": 0 is not a port number from 1 to 65535`},
		{"localhost:8080:3000", `port "localhost:8080:3000": "localhost" is not an IP address (write IPv6 in brackets)` + forms},
		{"[::1%eth0]:1:3000", `port "[::1%eth0]:1:3000": "::1%eth0" is not an IP address (write IPv6 in brackets)` + forms},
		{"[127.0.0.1]:1:3000", `port "[127.0.0.1]:1:3000": "127.0.0.1" is not an IP address (write IPv6 in brackets)` + forms},
		{"80", `port "80": programs in the sandbox cannot listen below 1024; let the program listen on 1024 or above and write HOSTPORT:PORT, for example 80:8080`},
		{"3128", `port "3128": sandbox port 3128 is taken by masen's relay; let the program listen on another port`},
		{"8080:3128", `port "8080:3128": sandbox port 3128 is taken by masen's relay; let the program listen on another port`},
	}
	for _, c := range bad {
		_, err := ParsePort(c.entry)
		if err == nil || err.Error() != c.want {
			t.Errorf("%q: got %v, want %s", c.entry, err, c.want)
		}
	}
}

func TestPortsOrderAndDuplicates(t *testing.T) {
	f := newFixture(t)
	in := f.input()
	in.Prepared = mustPrepare(t, "/home/u", "/home/u/proj", nil, []string{"3000", "8080:3000"}, nil, nil)
	in.CLIPorts = []string{"0.0.0.0:9000:9000"}
	s, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range s.Ports {
		got = append(got, p.Entry+"/"+p.Origin.String())
	}
	want := []string{"3000/top level", "8080:3000/top level", "0.0.0.0:9000:9000/command line"}
	if !slices.Equal(got, want) {
		t.Errorf("ports %v, want %v", got, want)
	}

	dup := `port "127.0.0.1:3000:3000" (top level) and "0.0.0.0:3000:3000" (command line) both use host port 3000 with different values; remove one or choose another host port`
	cases := []struct {
		name         string
		project, cli []string
		want         string
	}{
		{"project file and cli", []string{"127.0.0.1:3000:3000"}, []string{"0.0.0.0:3000:3000"}, dup},
		{"project file twice", []string{"3000", "3000:4000"}, nil, `port "3000" (top level) and "3000:4000" (top level) both use host port 3000 with different values; remove one or choose another host port`},
		{"cli twice", nil, []string{"3000", "[::1]:3000:5000"}, `port "3000" (command line) and "[::1]:3000:5000" (command line) both use host port 3000 with different values; remove one or choose another host port`},
		{"bad entry", []string{"abc"}, nil, `port "abc": "abc" is not a port number` + forms},
	}
	for _, c := range cases {
		in := f.input()
		p, err := prepareTop(nil, c.project, nil, nil, "/home/u", "/home/u/proj")
		if err == nil {
			in.Prepared, in.CLIPorts = p, c.cli
			_, err = Build(in)
		}
		if err == nil || err.Error() != c.want {
			t.Errorf("%s: got %v, want %s", c.name, err, c.want)
		}
	}
	// The same sandbox port on several host ports is permitted.
	if err := preparePorts([]string{"8080:3000", "8081:3000"}); err != nil {
		t.Error(err)
	}
	if err := preparePorts([]string{"127.0.0.1:3000:3000", "3000:4000"}); err == nil ||
		err.Error() != `port "127.0.0.1:3000:3000" (top level) and "3000:4000" (top level) both use host port 3000 with different values; remove one or choose another host port` {
		t.Errorf("Prepare duplicate: %v", err)
	}
	for _, e := range []string{"::3000", "127.0.0.1]:8080:3000", "[[::1]:8080:3000", "127.0.0.1:3000", "[::1]:3000"} {
		if err := preparePorts([]string{e}); err == nil || !strings.Contains(err.Error(), "write PORT, HOSTPORT:PORT or ADDRESS:HOSTPORT:PORT") {
			t.Errorf("Check %q: %v", e, err)
		}
	}
	if err := preparePorts([]string{"70000"}); err == nil {
		t.Error("Check accepted port 70000")
	}
}

func preparePorts(ports []string) error {
	_, err := prepareTop(nil, ports, nil, nil, "/home/u", "/home/u/proj")
	return err
}

// A project file entry 8080:3000 and the command line entry 3000 use different host ports.
func TestPortsProjectAndFlagCombine(t *testing.T) {
	ports, err := appendPorts([]Port{{Entry: "8080:3000", HostPort: 8080, SandboxPort: 3000, Origin: OriginProject}}, []string{"3000"}, OriginCLI)
	if err != nil || len(ports) != 2 || ports[1].HostPort != 3000 {
		t.Fatalf("ports = %+v, error = %v", ports, err)
	}
}

// A --port that equals a project file entry merges with it.
func TestPortsIdenticalFlagMerges(t *testing.T) {
	f := newFixture(t)
	in := f.input()
	in.Prepared = mustPrepare(t, "/home/u", "/home/u/proj", nil, []string{"3000"}, nil, nil)
	in.CLIPorts = []string{"127.0.0.1:3000:3000"}
	s, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Ports) != 1 || s.Ports[0].Origin != OriginProject {
		t.Errorf("ports %+v, want one port from the top level", s.Ports)
	}
}
