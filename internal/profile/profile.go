// Package profile locates, checks and strictly decodes masen profiles, and
// checks that the profile folder isn't writable from the sandbox.
//
// It imports only the standard library, go.yaml.in/yaml/v3 and
// golang.org/x/sys/unix. Its types are plain values, so package spec doesn't
// need to import it.
package profile

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Mount is one entry of the profile's mounts mapping.
type Mount struct {
	Path string
	Mode string // one of hide, ro, overlay, rw, dev; never empty after decoding
}

// Mounts keeps the order of the file.
type Mounts []Mount

// Profile is a decoded and validated profile.
type Profile struct {
	ID     string   `yaml:"profileId"`
	Mounts Mounts   `yaml:"mounts"`
	Allow  []string `yaml:"allow"`
	Env    []string `yaml:"env"`

	// IDLine is the 1-based line of profileId and IDComment its trailing
	// comment (with the '#'), both filled by Parse.
	IDLine    int    `yaml:"-"`
	IDComment string `yaml:"-"`
}

// ErrNoProfileID is returned (wrapped) by Parse for a missing, null or empty
// profileId.
var ErrNoProfileID = errors.New("profileId is missing")

var errIDLine = errors.New(`profileId must be on one line, e.g. profileId: "/home/you/src/x"`)

// findID checks that profileId is written on one line of its own and fills
// IDLine and IDComment. p was decoded from data.
func (p *Profile) findID(data []byte) error {
	if p.ID == "" {
		return ErrNoProfileID
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode || doc.Content[0].Style&yaml.FlowStyle != 0 {
		return errIDLine
	}
	m := doc.Content[0]
	for i := 0; i+1 < len(m.Content); i += 2 {
		k := m.Content[i]
		if k.Value != "profileId" {
			continue
		}
		lines := bytes.Split(data, []byte("\n"))
		if k.Line < 1 || k.Line > len(lines) {
			return errIDLine
		}
		var one struct {
			ID string `yaml:"profileId"`
		}
		dec := yaml.NewDecoder(bytes.NewReader(lines[k.Line-1]))
		dec.KnownFields(true)
		if err := dec.Decode(&one); err != nil || one.ID != p.ID {
			return errIDLine
		}
		var n yaml.Node
		if err := yaml.Unmarshal(lines[k.Line-1], &n); err != nil || len(n.Content) == 0 || len(n.Content[0].Content) < 2 {
			return errIDLine
		}
		kn, vn := n.Content[0].Content[0], n.Content[0].Content[1]
		p.IDLine = k.Line
		p.IDComment = vn.LineComment
		if p.IDComment == "" {
			p.IDComment = kn.LineComment
		}
		return nil
	}
	return errIDLine
}

var envNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
var hostRE = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?\.?$`)

// ValidMode reports whether m is one of the five mount modes.
func ValidMode(m string) bool {
	switch m {
	case "hide", "ro", "overlay", "rw", "dev":
		return true
	}
	return false
}

// UnmarshalYAML decodes the mounts mapping through its node, so the file order
// is kept and duplicate keys are rejected.
func (m *Mounts) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode && n.Tag == "!!null" {
		return nil
	}
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: mounts must be a mapping of path to mode", n.Line)
	}
	seen := map[string]bool{}
	var out Mounts
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Kind != yaml.ScalarNode || k.Tag != "!!str" {
			return fmt.Errorf("line %d: a mount path must be a plain string", k.Line)
		}
		if v.Kind != yaml.ScalarNode {
			return fmt.Errorf("line %d: the mode of %q must be a plain string", v.Line, k.Value)
		}
		if seen[k.Value] {
			return fmt.Errorf("line %d: mount path %q is listed twice", k.Line, k.Value)
		}
		seen[k.Value] = true
		mode := v.Value
		if v.Tag == "!!null" {
			mode = ""
		}
		out = append(out, Mount{Path: k.Value, Mode: mode})
	}
	*m = out
	return nil
}

// validate checks every value and normalises empty modes to "ro".
func (p *Profile) validate() error {
	for i, m := range p.Mounts {
		if m.Path == "" || strings.ContainsRune(m.Path, 0) {
			return fmt.Errorf("mounts: invalid path %q", m.Path)
		}
		if m.Mode == "" {
			p.Mounts[i].Mode = "ro"
		} else if !ValidMode(m.Mode) {
			return fmt.Errorf("mounts: mode %q of %q is not one of hide, ro, overlay, rw, dev", m.Mode, m.Path)
		}
	}
	for _, a := range p.Allow {
		if err := validAllow(a); err != nil {
			return fmt.Errorf("allow: %q: %w", a, err)
		}
	}
	for _, e := range p.Env {
		if !envNameRE.MatchString(e) {
			return fmt.Errorf("env: %q is not a valid variable name", e)
		}
	}
	return nil
}

func validAllow(s string) error {
	host, port := s, ""
	switch {
	case strings.HasPrefix(s, "["):
		end := strings.Index(s, "]")
		if end < 0 {
			return errors.New("missing ]")
		}
		a, err := netip.ParseAddr(s[1:end])
		if err == nil && a.Zone() != "" {
			return errors.New("IPv6 zones like %eth0 are not allowed in allow entries")
		}
		if err != nil || !a.Is6() {
			return errors.New("brackets need an IPv6 address")
		}
		rest := s[end+1:]
		if rest == "" {
			return nil
		}
		if !strings.HasPrefix(rest, ":") {
			return errors.New("expected :port after ]")
		}
		return validPort(rest[1:])
	case isIP(s):
		if a, _ := netip.ParseAddr(s); a.Is6() {
			return errors.New("write IPv6 addresses in brackets, like [::1] or [::1]:8080")
		}
		return nil
	case strings.Count(s, ":") == 1:
		host, port, _ = strings.Cut(s, ":")
	case strings.Contains(s, ":"):
		return errors.New("an IPv6 address with a port needs brackets, like [::1]:8080")
	}
	if !hostRE.MatchString(host) && !isIP(host) {
		return errors.New("not a valid host name or IP address")
	}
	if port != "" || strings.HasSuffix(s, ":") {
		return validPort(port)
	}
	return nil
}

func isIP(s string) bool {
	_, err := netip.ParseAddr(s)
	return err == nil && net.ParseIP(s) != nil
}

func validPort(p string) error {
	n, err := strconv.Atoi(p)
	if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != p {
		return errors.New("port must be a number from 1 to 65535")
	}
	return nil
}
