package project

import (
	"fmt"
	"strings"
	"unicode"
)

const headerPrefix = "# masen project file for "

// ImportText returns the template with the first line "# masen project file for
// <physicalCwd>". It replaces a first line that starts with "# masen project file for
// ". The variables stay as written. ImportText does not parse the text as YAML,
// because the save checks it.
func ImportText(template []byte, physicalCwd string) ([]byte, error) {
	if strings.IndexFunc(physicalCwd, unicode.IsControl) >= 0 {
		return nil, fmt.Errorf("--import does not work in %s: its path contains a control character; rename the directory", physicalCwd)
	}
	body := string(template)
	if strings.HasPrefix(body, headerPrefix) {
		_, body, _ = strings.Cut(body, "\n")
	}
	return []byte(headerPrefix + physicalCwd + "\n" + body), nil
}
