package project

import (
	"fmt"

	"go.yaml.in/yaml/v3"
)

// Profile is one item of profiles: a name and the grants that an entrypoint
// gets when its use list names the profile.
type Profile struct {
	Name string
	Grants
}

// Profiles keeps the order of the file. The names are unique.
type Profiles []Profile

// UnmarshalYAML decodes the list through its nodes, so that each error names the
// line of the item or field with the fault.
func (ps *Profiles) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode && n.Tag == "!!null" {
		return nil
	}
	if n.Kind != yaml.SequenceNode {
		return fmt.Errorf("line %d: profiles must be a list", n.Line)
	}
	seen := map[string]bool{}
	var out Profiles
	for _, item := range n.Content {
		p, err := decodeProfile(item)
		if err != nil {
			return err
		}
		if seen[p.Name] {
			return fmt.Errorf("line %d: profile name %q is listed twice", item.Line, p.Name)
		}
		seen[p.Name] = true
		out = append(out, p)
	}
	*ps = out
	return nil
}

func decodeProfile(n *yaml.Node) (Profile, error) {
	var p Profile
	if n.Kind != yaml.MappingNode {
		return p, fmt.Errorf("line %d: a profile must be a mapping with name and optional mounts, env, allow and ports", n.Line)
	}
	seen := map[string]bool{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if seen[k.Value] {
			return p, fmt.Errorf("line %d: profile field %q is given twice", k.Line, k.Value)
		}
		seen[k.Value] = true
		var err error
		switch k.Value {
		case "name":
			if !isPlainString(v) || !entrypointNameRE.MatchString(v.Value) {
				return p, fmt.Errorf("line %d: profile name must be letters, digits, '.', '_' or '-'", v.Line)
			}
			p.Name = v.Value
		case "mounts":
			err = v.Decode(&p.Grants.Mounts)
		case "env":
			err = v.Decode(&p.Grants.Env)
		case "allow":
			err = v.Decode(&p.Grants.Allow)
		case "ports":
			err = v.Decode(&p.Grants.Ports)
		case "use":
			return p, fmt.Errorf("line %d: a profile cannot have use. Only an entrypoint has use", k.Line)
		default:
			return p, fmt.Errorf("line %d: field %q not allowed in a profile (use name, mounts, env, allow, ports)", k.Line, k.Value)
		}
		if err != nil {
			return p, err
		}
	}
	if !seen["name"] {
		return p, fmt.Errorf("line %d: profile needs a name", n.Line)
	}
	return p, nil
}

// checkUse refuses a use name that no profile has. root is the top node of the
// text that p came from. It gives the line of each name.
func (p *File) checkUse(root *yaml.Node) error {
	known := map[string]bool{}
	for _, pr := range p.Profiles {
		known[pr.Name] = true
	}
	eps := mapValue(root, "entrypoints")
	for i, ep := range p.Entrypoints {
		uses := mapValue(child(eps, i), "use")
		for j, name := range ep.Use {
			if !known[name] {
				return withLine(child(uses, j).Line, fmt.Errorf("entrypoint %q uses profile %q, which is not in profiles", ep.Name, name))
			}
		}
	}
	return nil
}
