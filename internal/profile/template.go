package profile

import (
	"strconv"
	"strings"
	"unicode"
)

const templateBody = `#
# Everything is commented out, so this profile grants nothing beyond the
# defaults: the current folder read-write, read-only system folders, an
# empty home folder and no network. Remove the '#' to use an entry.
#
# mounts: host paths the program can see, at the same path.
# Modes: hide (replaced by an empty file or folder), ro (read-only, the
# default), overlay (writable, changes discarded at exit), rw (changes
# reach the host). Relative paths are relative to the current folder.
#mounts:
#  ~/.gitconfig: ro
#
# allow: hosts the program can reach through the proxy. "host" allows
# ports 80 and 443; any other port needs "host:port".
#allow:
#  - github.com
#
# env: names of host variables to pass in. Values are never stored here.
#env:
#  - GOFLAGS
`

// Template returns the commented template for a new profile. name is the
// --profile value, or "" for the current folder's profile, in which case
// physicalCwd is named in the header. Everything after the header is a comment,
// so the text decodes to an empty profile.
func Template(name, physicalCwd string) []byte {
	var b strings.Builder
	if name != "" {
		b.WriteString("# masen profile " + name + "\n")
	} else {
		folder := physicalCwd
		if strings.IndexFunc(folder, unicode.IsControl) >= 0 {
			folder = strconv.Quote(folder)
		}
		b.WriteString("# masen profile for " + folder + "\n")
		b.WriteString("# (the file name is a hash of that folder's path)\n")
	}
	b.WriteString(templateBody)
	return []byte(b.String())
}
