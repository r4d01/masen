package profile

import (
	"strconv"
	"strings"
	"unicode"
)

const templateBody = `#
# Everything below is commented out, so this profile grants nothing beyond
# the defaults: the current folder read-write, read-only system folders, an
# empty home folder and no network. Remove the '#' to use an entry.
#
# mounts: host paths the program can see, at the same path.
# Modes: hide (replaced by an empty file or folder), ro (read-only, the
# default), overlay (writable, changes discarded at exit), rw (changes
# reach the host), dev (device nodes only, e.g. /dev/ttyACM0; the device
# grants whatever it allows, whatever the mode). Relative paths are
# relative to the current folder.
#mounts:
#  ~/.gitconfig: ro
#  /dev/ttyACM0: dev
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

// header returns the first lines of a new profile's text: the folder, quoted
// when it holds a control character, so the header always stays comment lines.
func header(physicalCwd string) string {
	folder := physicalCwd
	if strings.IndexFunc(folder, func(r rune) bool { return r != ' ' && !unicode.IsPrint(r) }) >= 0 {
		folder = strconv.Quote(folder)
	}
	return "# masen profile for " + folder + "\n" +
		"# (the file name is a hash of that folder's path)\n"
}

// idLines returns the comment and the profileId line. strconv.Quote's output
// is valid YAML double-quoted syntax, so the line is always one line.
func idLines(physicalCwd string) string {
	return "#\n" +
		"# profileId names this profile in the clone list of masen --init. It is a\n" +
		"# free label: masen never compares it with the folder.\n" +
		"profileId: " + strconv.Quote(physicalCwd) + "\n"
}

// Template returns the commented template for a new profile of physicalCwd.
// Everything except profileId is a comment, so the text decodes to a profile
// with only ID set.
func Template(physicalCwd string) []byte {
	return []byte(header(physicalCwd) + idLines(physicalCwd) + templateBody)
}
