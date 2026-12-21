package project

import (
	"fmt"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Entrypoint is a named command that the project file can start in the sandbox.
type Entrypoint struct {
	Name        string
	Command     []string // runs without a shell, as a program with its arguments
	Description string   // optional
	Use         []string // names of profiles, in order; optional
}

// Entrypoints keeps the order of the file. The names are unique.
type Entrypoints []Entrypoint

var entrypointNameRE = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// UnmarshalYAML decodes the list through its nodes, so that each error names the
// line of the entry or field with the fault.
func (e *Entrypoints) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode && n.Tag == "!!null" {
		return nil
	}
	if n.Kind != yaml.SequenceNode {
		return fmt.Errorf("line %d: entrypoints must be a list", n.Line)
	}
	seen := map[string]bool{}
	var out Entrypoints
	for _, item := range n.Content {
		ep, err := decodeEntrypoint(item)
		if err != nil {
			return err
		}
		if seen[ep.Name] {
			return fmt.Errorf("line %d: entrypoint name %q is listed twice", item.Line, ep.Name)
		}
		seen[ep.Name] = true
		out = append(out, ep)
	}
	*e = out
	return nil
}

func decodeEntrypoint(n *yaml.Node) (Entrypoint, error) {
	var ep Entrypoint
	if n.Kind != yaml.MappingNode {
		return ep, fmt.Errorf("line %d: an entrypoint must be a mapping with name, command and optional description", n.Line)
	}
	seen := map[string]bool{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if seen[k.Value] {
			return ep, fmt.Errorf("line %d: entrypoint field %q is given twice", k.Line, k.Value)
		}
		seen[k.Value] = true
		switch k.Value {
		case "name":
			if !isPlainString(v) || !entrypointNameRE.MatchString(v.Value) {
				return ep, fmt.Errorf("line %d: entrypoint name must be letters, digits, '.', '_' or '-'", v.Line)
			}
			ep.Name = v.Value
		case "description":
			if !isPlainString(v) {
				return ep, fmt.Errorf("line %d: entrypoint description must be a string", v.Line)
			}
			ep.Description = v.Value
		case "command":
			if v.Kind != yaml.SequenceNode || len(v.Content) == 0 {
				return ep, fmt.Errorf("line %d: entrypoint command must be a non-empty list of strings", v.Line)
			}
			for _, w := range v.Content {
				if w.Kind != yaml.ScalarNode || w.Tag != "!!str" {
					return ep, fmt.Errorf("line %d: entrypoint command must be a non-empty list of strings", w.Line)
				}
				if strings.Contains(w.Value, "\x00") {
					return ep, fmt.Errorf("line %d: entrypoint command must not contain a NUL character", w.Line)
				}
				ep.Command = append(ep.Command, w.Value)
			}
			if ep.Command[0] == "" {
				return ep, fmt.Errorf("line %d: entrypoint command needs a program name as its first element", v.Content[0].Line)
			}
		case "use":
			if v.Kind != yaml.SequenceNode {
				return ep, fmt.Errorf("line %d: entrypoint use must be a list of profile names", v.Line)
			}
			for _, w := range v.Content {
				if !isPlainString(w) {
					return ep, fmt.Errorf("line %d: entrypoint use must be a list of profile names", w.Line)
				}
				ep.Use = append(ep.Use, w.Value)
			}
		default:
			return ep, fmt.Errorf("line %d: field %q not allowed in an entrypoint (use name, command, description, use)", k.Line, k.Value)
		}
	}
	switch {
	case !seen["name"]:
		return ep, fmt.Errorf("line %d: entrypoint needs a name", n.Line)
	case !seen["command"]:
		return ep, fmt.Errorf("line %d: entrypoint %q needs a command", n.Line, ep.Name)
	}
	return ep, nil
}

func isPlainString(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Tag == "!!str"
}
