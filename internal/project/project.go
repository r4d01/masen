// Package project locates, checks and strictly decodes masen project files. It also
// checks that the sandbox cannot write to the config directory.
//
// It imports package spec for the value rules, go.yaml.in/yaml/v3,
// golang.org/x/sys/unix and the standard library. Its types are plain values, so
// package spec does not need to import it.
package project

import (
	"fmt"
	"strings"

	"github.com/r4d01/masen/internal/spec"
	"go.yaml.in/yaml/v3"
)

// Mounts keeps the order of the file. After validation, no mode is empty.
type Mounts []spec.MountEntry

// Grants is what a sandbox gets from one source: the top level of the project
// file or one profile. The later spec.PrepareSources call checks the allow entries,
// the ports and the env names.
type Grants struct {
	Mounts Mounts    `yaml:"mounts"`
	Ports  grantList `yaml:"ports"`
	Allow  grantList `yaml:"allow"`
	Env    grantList `yaml:"env"`
}

// grantList is a list of strings. The YAML decoder drops a null item without a
// message, so UnmarshalYAML refuses it and gives its line.
type grantList []string

// UnmarshalYAML decodes the list and refuses a null item, also through an alias.
// ShortTag follows an alias to its target. A quoted "NULL" is a string and stays valid.
func (g *grantList) UnmarshalYAML(n *yaml.Node) error {
	var values []string
	if err := n.Decode(&values); err != nil {
		return err
	}
	for _, item := range followAlias(n).Content {
		if item.ShortTag() == "!!null" {
			return fmt.Errorf("line %d: null item in a grant list. Remove the item or quote the name", item.Line)
		}
	}
	*g = values
	return nil
}

// File holds the decoded YAML. Its Grants are the top level.
type File struct {
	Grants      `yaml:",inline"`
	Profiles    Profiles    `yaml:"profiles"`
	Entrypoints Entrypoints `yaml:"entrypoints"`
}

// UnmarshalYAML decodes the mounts mapping through its node. This keeps the
// order of the file and rejects duplicate keys.
func (m *Mounts) UnmarshalYAML(n *yaml.Node) error {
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
		out = append(out, spec.MountEntry{Path: k.Value, Mode: spec.Mode(mode)})
	}
	*m = out
	return nil
}

// validate checks the grants of the top level and of each profile.
func (p *File) validate() error {
	if err := p.Grants.validate(); err != nil {
		return err
	}
	for i := range p.Profiles {
		if err := p.Profiles[i].Grants.validate(); err != nil {
			return fmt.Errorf("profile %s: %w", p.Profiles[i].Name, err)
		}
	}
	return nil
}

// validate checks each mount path and mode, and changes an empty mode to "ro".
func (g *Grants) validate() error {
	for i, m := range g.Mounts {
		if m.Path == "" || strings.ContainsRune(m.Path, 0) {
			return fmt.Errorf("mounts: invalid path %q", m.Path)
		}
		mode, err := spec.ParseMode(string(m.Mode))
		if err != nil {
			return fmt.Errorf("mounts: %q: %w", m.Path, err)
		}
		g.Mounts[i].Mode = mode
	}
	return nil
}
