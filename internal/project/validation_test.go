package project_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/r4d01/masen/internal/project"
	"github.com/r4d01/masen/internal/spec"
)

// accepted reports whether a project file text passes project.Parse and spec.PrepareSources.
// Each of them can refuse a value.
func accepted(t *testing.T, text string) bool {
	t.Helper()
	p, err := project.Parse([]byte(text), project.Variables{})
	if err != nil {
		return false
	}
	return func() bool {
		_, err := spec.PrepareSources([]spec.Source{{Origin: spec.OriginProject, Mounts: p.Mounts, Ports: p.Ports, Allow: p.Allow, Env: p.Env}}, "/home/u", "/home/u/proj")
		return err == nil
	}()
}

func yamlQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// listProject puts one value into a list section of a project file.
func listProject(section, value string) string {
	return fmt.Sprintf("%s:\n  - %s\n", section, yamlQuote(value))
}

type valueCase struct {
	name  string
	value string
	ok    bool
}

func runListCases(t *testing.T, section string, cases []valueCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := accepted(t, listProject(section, c.value)); got != c.ok {
				t.Errorf("%s entry %q: accepted = %v, want %v", section, c.value, got, c.ok)
			}
		})
	}
}

func TestBaselineAllow(t *testing.T) {
	runListCases(t, "allow", []valueCase{
		{"host", "example.com", true},
		{"host with port", "example.com:443", true},
		{"trailing dot", "example.com.", true},
		{"upper case", "Example.COM", true},
		{"ipv4", "10.0.0.1", true},
		{"ipv4 with port", "10.0.0.1:8080", true},
		{"bracketed ipv6", "[::1]", true},
		{"bracketed ipv6 with port", "[::1]:8080", true},
		{"bare ipv6", "::1", false},
		{"bare ipv6 with port", "::1:8080", false},
		{"bracketed ipv4", "[10.0.0.1]", false},
		{"missing closing bracket", "[::1", false},
		{"text after bracket", "[::1]x", false},
		{"bracketed zone", "[fe80::1%eth0]", false},
		{"bare zone", "fe80::1%eth0", false},
		{"empty port", "example.com:", false},
		{"empty port in brackets", "[::1]:", false},
		{"port zero", "example.com:0", false},
		{"port too large", "example.com:65536", false},
		{"port leading zero", "example.com:080", false},
		{"port sign", "example.com:+80", false},
		{"port letters", "example.com:http", false},
		{"two dots", "a..b", false},
		{"leading dot", ".example.com", false},
		{"wildcard", "*.example.com", false},
		{"slash", "example.com/x", false},
		{"space", "exa mple.com", false},
		{"at sign", "user@example.com", false},
		{"leading hyphen", "-example.com", false},
		{"hyphen before a dot", "example-.com", true},
		{"underscore", "my_host.example.com", true},
		{"empty", "", false},
		{"only a dot", ".", false},
		{"only a colon", ":", false},
	})
}

func TestBaselinePorts(t *testing.T) {
	runListCases(t, "ports", []valueCase{
		{"port", "8080", true},
		{"host and sandbox port", "80:8080", true},
		{"address and port", "127.0.0.1:8080", false},
		{"address, host port and port", "127.0.0.1:80:8080", true},
		{"sandbox port below 1024", "8080:80", false},
		{"bracketed ipv6", "[::1]:80:8080", true},
		{"bracketed ipv6 without host port", "[::1]:8080", false},
		{"leading zeros on port", "08080", true},
		{"leading zeros", "080", false},
		{"leading zeros on host port", "080:8080", true},
		{"port zero", "0", false},
		{"port too large", "65536", false},
		{"sign", "+80", false},
		{"letters", "http", false},
		{"empty", "", false},
		{"trailing colon", "8080:", false},
		{"hostname as address", "localhost:8080:80", false},
		{"relay port", "3128", false},
	})
}

func TestBaselineMountModes(t *testing.T) {
	cases := []valueCase{
		{"hide", "hide", true},
		{"ro", "ro", true},
		{"overlay", "overlay", true},
		{"rw", "rw", true},
		{"dev", "dev", true},
		{"upper case", "RW", false},
		{"padded", " rw", false},
		{"unknown", "readwrite", false},
		{"number", "080", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			text := "mounts:\n  /data: " + yamlQuote(c.value) + "\n"
			if got := accepted(t, text); got != c.ok {
				t.Errorf("mode %q: accepted = %v, want %v", c.value, got, c.ok)
			}
		})
	}
}

func TestBaselineEmptyMounts(t *testing.T) {
	for name, text := range map[string]string{
		"null mode":         "mounts:\n  /data:\n",
		"explicit null":     "mounts:\n  /data: null\n",
		"tilde null":        "mounts:\n  /data: ~\n",
		"empty string mode": "mounts:\n  /data: ''\n",
	} {
		t.Run(name, func(t *testing.T) {
			if !accepted(t, text) {
				t.Errorf("an empty mode must mean ro and be accepted")
			}
			p, err := project.Parse([]byte(text), project.Variables{})
			if err != nil {
				t.Fatal(err)
			}
			if got := p.Mounts[0].Mode; got != "ro" {
				t.Errorf("mode = %q, want ro", got)
			}
		})
	}
}

func TestBaselineEnvNames(t *testing.T) {
	runListCases(t, "env", []valueCase{
		{"plain", "FOO", true},
		{"lower case", "foo_bar", true},
		{"leading underscore", "_FOO", true},
		{"digits inside", "FOO1", true},
		{"leading digit", "1FOO", false},
		{"hyphen", "FOO-BAR", false},
		{"dot", "FOO.BAR", false},
		{"equals sign", "FOO=bar", false},
		{"space", "FOO BAR", false},
		{"empty", "", false},
		{"HOME", "HOME", false},
		{"MASEN", "MASEN", false},
		{"HTTP_PROXY", "HTTP_PROXY", false},
		{"https_proxy", "https_proxy", false},
		{"NO_PROXY", "NO_PROXY", false},
		{"NODE_USE_ENV_PROXY", "NODE_USE_ENV_PROXY", false},
	})
}
