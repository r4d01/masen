package project

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"
)

const (
	variablePrefix = "${masen."
	varWorkingDir  = "WorkingDirectory"
	varClaudeName  = "ClaudeCodeEscapedWorkingDirectoryPath"
	varUserID      = "UserID"
	varWayland     = "WaylandDisplay"
	knownVariables = "${masen." + varWorkingDir + "}, ${masen." + varClaudeName + "}, ${masen." + varUserID + "}, ${masen." + varWayland + "}"

	// defaultWaylandDisplay is the socket name when the host has no
	// WAYLAND_DISPLAY. The variable is then never empty.
	defaultWaylandDisplay = "wayland-0"
)

// Variables holds the values of the ${masen.*} variables.
type Variables struct {
	WorkingDir     string // the physical path of the working directory
	UserID         int
	WaylandDisplay string // WAYLAND_DISPLAY of the host, empty when unset
}

// waylandDisplay returns the display name, or wayland-0 when the name is empty.
// It refuses a name that is not a plain file name, so that a path built from it
// stays inside the runtime directory.
func (v Variables) waylandDisplay() (string, error) {
	d := v.WaylandDisplay
	switch {
	case d == "":
		return defaultWaylandDisplay, nil
	case strings.Contains(d, "/") || d == "." || d == "..":
		return "", fmt.Errorf("WAYLAND_DISPLAY is %q, not a socket name. Write the socket path in the project file instead", d)
	case strings.IndexFunc(d, unicode.IsControl) >= 0:
		return "", fmt.Errorf("WAYLAND_DISPLAY is %q, which has a control character. Write the socket path in the project file instead", d)
	}
	return d, nil
}

// value returns the value of the variable name.
func (v Variables) value(name string) (string, error) {
	switch name {
	case varWorkingDir:
		return v.WorkingDir, nil
	case varClaudeName:
		return claudeName(v.WorkingDir), nil
	case varUserID:
		return strconv.Itoa(v.UserID), nil
	case varWayland:
		d, err := v.waylandDisplay()
		if err != nil {
			return "", fmt.Errorf("cannot expand ${masen.%s}: %v", varWayland, err)
		}
		return d, nil
	}
	return "", fmt.Errorf("unknown variable %s%s}. Use one of: %s", variablePrefix, name, knownVariables)
}

// expand scans s once, from left to right, and replaces each variable. It does
// not scan the inserted values again.
func (v Variables) expand(s string) (string, error) {
	var out strings.Builder
	for {
		start := strings.Index(s, variablePrefix)
		if start < 0 {
			out.WriteString(s)
			return out.String(), nil
		}
		out.WriteString(s[:start])
		s = s[start+len(variablePrefix):]
		end := strings.IndexByte(s, '}')
		if end < 0 {
			return "", fmt.Errorf("%s has no closing }", variablePrefix)
		}
		val, err := v.value(s[:end])
		if err != nil {
			return "", err
		}
		out.WriteString(val)
		s = s[end+1:]
	}
}

// expandProject expands the variables in the mount paths and the entrypoint
// commands of p. root is the top node of the text that p came from. It gives the
// line of each value for the errors. Other values stay as written.
func expandProject(p *File, root *yaml.Node, v Variables) error {
	if err := v.expandMounts(p.Mounts, mapValue(root, "mounts")); err != nil {
		return err
	}
	profiles := mapValue(root, "profiles")
	for i := range p.Profiles {
		if err := v.expandMounts(p.Profiles[i].Mounts, mapValue(child(profiles, i), "mounts")); err != nil {
			return err
		}
	}
	eps := mapValue(root, "entrypoints")
	for i := range p.Entrypoints {
		words := mapValue(child(eps, i), "command")
		for j, w := range p.Entrypoints[i].Command {
			w, err := v.expand(w)
			if err != nil {
				return withLine(child(words, j).Line, err)
			}
			p.Entrypoints[i].Command[j] = w
		}
	}
	return nil
}

// expandMounts expands the variables in the paths of mounts. node is the
// mapping that the mounts came from.
func (v Variables) expandMounts(mounts Mounts, node *yaml.Node) error {
	for i := range mounts {
		path, err := v.expand(mounts[i].Path)
		if err != nil {
			return withLine(child(node, 2*i).Line, err)
		}
		mounts[i].Path = path
	}
	return nil
}

// withLine adds the line to err. A line of 0 means that the line is unknown, for
// example when the value came from a YAML merge. Then err stays as it is.
func withLine(line int, err error) error {
	if line == 0 {
		return err
	}
	return fmt.Errorf("line %d: %w", line, err)
}

// followAlias follows alias nodes to the node that holds the content. A nil
// node stays nil.
func followAlias(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

// child returns the i-th child of n. It follows the aliases of n and of the
// child. If there is no such child, it returns the nearest node that exists, so
// that the caller can use its line. A nil n gives an empty node, which has line
// 0.
func child(n *yaml.Node, i int) *yaml.Node {
	n = followAlias(n)
	if n == nil {
		return &yaml.Node{}
	}
	if i < 0 || i >= len(n.Content) {
		return n
	}
	return followAlias(n.Content[i])
}

// mapValue returns the value of key in the mapping node n, or nil. It follows
// aliases.
func mapValue(n *yaml.Node, key string) *yaml.Node {
	n = followAlias(n)
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return followAlias(n.Content[i+1])
		}
	}
	return nil
}

// claudeName replaces each rune that is not an ASCII letter or digit with one
// "-". The result is the name of the Claude Code session directory for a path.
func claudeName(path string) string {
	var b strings.Builder
	for _, r := range path {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return b.String()
}
