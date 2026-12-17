package profile

// ImportText makes the text the editor shows for --import. It changes the
// template in two ways only: it adds a first line naming the folder, and it
// replaces each ${masen.<Name>} variable. The text is not parsed here; the
// save checks it.

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

const (
	variablePrefix = "${masen."
	varWorkingDir  = "WorkingDirectory"
	varClaudeName  = "ClaudeCodeEscapedWorkingDirectoryPath"
	varUserID      = "UserID"
	varWayland     = "WaylandDisplay"
	knownVariables = "${masen." + varWorkingDir + "}, ${masen." + varClaudeName + "}, ${masen." + varUserID + "}, ${masen." + varWayland + "}"

	// yamlPunctuation holds the characters that make YAML read a path
	// differently in a plain, quoted or flow value.
	yamlPunctuation = "\"'\\#:,[]{}"
)

// ImportHost is what --import reads from the host: the user's numeric id and
// $WAYLAND_DISPLAY, empty when unset.
type ImportHost struct {
	UserID         int
	WaylandDisplay string
}

// defaultWaylandDisplay is the socket name used when $WAYLAND_DISPLAY is unset
// or empty, so the variable is never empty.
const defaultWaylandDisplay = "wayland-0"

// waylandDisplay is $WAYLAND_DISPLAY, or wayland-0 when that is empty. It
// refuses anything that is not a plain file name, so that a path built from it
// stays inside the runtime folder.
func (h ImportHost) waylandDisplay() (string, error) {
	d := h.WaylandDisplay
	if d == "" {
		return defaultWaylandDisplay, nil
	}
	if strings.Contains(d, "/") || d == "." || d == ".." {
		return "", fmt.Errorf("WAYLAND_DISPLAY is %q, not a socket name; write the socket path into the template instead", d)
	}
	if strings.IndexFunc(d, func(r rune) bool { return unicode.IsControl(r) || strings.ContainsRune(yamlPunctuation, r) }) >= 0 {
		return "", fmt.Errorf("WAYLAND_DISPLAY is %q, which contains a control character or one of the characters YAML can read differently; write the socket path into the template instead", d)
	}
	return d, nil
}

// ImportText returns "# masen profile for <physicalCwd>" followed by the
// template with its variables expanded. Errors from the template carry its
// 1-based line number.
func ImportText(template []byte, physicalCwd string, host ImportHost) ([]byte, error) {
	if strings.IndexFunc(physicalCwd, unicode.IsControl) >= 0 {
		return nil, fmt.Errorf("--import does not work in %s: its path contains a control character; rename the folder", physicalCwd)
	}
	value := func(name string, line int) (string, error) {
		switch name {
		case varWorkingDir:
			if i := strings.IndexAny(physicalCwd, yamlPunctuation); i >= 0 {
				return "", fmt.Errorf("line %d: cannot expand ${masen.%s}: the folder path contains \"%c\", which YAML can read differently; rename the folder or use a template without ${masen.%s}",
					line, varWorkingDir, physicalCwd[i], varWorkingDir)
			}
			return physicalCwd, nil
		case varClaudeName:
			return claudeName(physicalCwd), nil
		case varUserID:
			return strconv.Itoa(host.UserID), nil
		case varWayland:
			d, err := host.waylandDisplay()
			if err != nil {
				return "", fmt.Errorf("line %d: cannot expand ${masen.%s}: %v", line, varWayland, err)
			}
			return d, nil
		}
		return "", fmt.Errorf("line %d: unknown variable %s%s}; known: %s", line, variablePrefix, name, knownVariables)
	}
	body, err := expand(template, value)
	if err != nil {
		return nil, err
	}
	return append([]byte("# masen profile for "+physicalCwd+"\n"), body...), nil
}

// expand scans the template once, left to right, and replaces each variable
// with value(name, line). Inserted values are not scanned again.
func expand(template []byte, value func(name string, line int) (string, error)) ([]byte, error) {
	var out bytes.Buffer
	for i, line := range bytes.SplitAfter(template, []byte("\n")) {
		n := i + 1
		rest := string(line)
		for {
			start := strings.Index(rest, variablePrefix)
			if start < 0 {
				out.WriteString(rest)
				break
			}
			out.WriteString(rest[:start])
			rest = rest[start+len(variablePrefix):]
			end := strings.IndexByte(rest, '}')
			if end < 0 {
				return nil, fmt.Errorf("line %d: %s is not closed with } on the same line", n, variablePrefix)
			}
			v, err := value(rest[:end], n)
			if err != nil {
				return nil, err
			}
			out.WriteString(v)
			rest = rest[end+1:]
		}
	}
	return out.Bytes(), nil
}

// claudeName replaces every rune that is not an ASCII letter or digit with
// one "-", the name of Claude Code's session folder for a path.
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
