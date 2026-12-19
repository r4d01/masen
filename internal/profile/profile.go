// Package profile locates, checks and strictly decodes masen profiles, and
// checks that the profile folder isn't writable from the sandbox.
//
// It imports package spec for the value rules, go.yaml.in/yaml/v3,
// golang.org/x/sys/unix and the standard library. Its types are plain values,
// so package spec doesn't need to import it.
package profile

import (
	"fmt"
	"strings"

	"github.com/r4d01/masen/internal/spec"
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
	Mounts      Mounts      `yaml:"mounts"`
	Ports       []string    `yaml:"ports"`
	Allow       []string    `yaml:"allow"`
	Env         []string    `yaml:"env"`
	Entrypoints Entrypoints `yaml:"entrypoints"`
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
		mode, err := spec.ParseMode(m.Mode)
		if err != nil {
			return fmt.Errorf("mounts: %q: %w", m.Path, err)
		}
		p.Mounts[i].Mode = string(mode)
	}
	for _, a := range p.Allow {
		if _, err := spec.ParseAllow(a); err != nil {
			return err
		}
	}
	for _, e := range p.Env {
		if err := spec.CheckEnvName(e); err != nil {
			return err
		}
	}
	return nil
}
