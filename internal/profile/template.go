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

// header returns the first line(s) of a new profile's text: the profile's
// name, or the folder for the current folder's profile (quoted when it holds a
// control character, so the header always stays comment lines).
func header(name, physicalCwd string) string {
	if name != "" {
		return "# masen profile " + name + "\n"
	}
	folder := physicalCwd
	if strings.IndexFunc(folder, unicode.IsControl) >= 0 {
		folder = strconv.Quote(folder)
	}
	return "# masen profile for " + folder + "\n" +
		"# (the file name is a hash of that folder's path)\n"
}

// Template returns the commented template for a new profile. name is the
// --profile value, or "" for the current folder's profile, in which case
// physicalCwd is named in the header. Everything after the header is a comment,
// so the text decodes to an empty profile.
func Template(name, physicalCwd string) []byte {
	return []byte(header(name, physicalCwd) + templateBody)
}
