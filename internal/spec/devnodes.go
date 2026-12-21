package spec

import (
	"fmt"
	"io/fs"
)

// DevNode is a node of the own /dev of the sandbox. For a node with Subtree,
// masen also refuses everything below it as a mount destination.
type DevNode struct {
	Path    string
	Subtree bool
}

// DevNodes are the nodes of the own /dev of the sandbox. Masen refuses them as
// mount destinations. The list copies what the --dev option of bubblewrap makes
// (measured with 0.12.0; /dev/console only with a terminal). An end-to-end test
// checks it against the real bubblewrap. Do not change it.
var DevNodes = []DevNode{
	{"/dev/null", false}, {"/dev/zero", false}, {"/dev/full", false},
	{"/dev/random", false}, {"/dev/urandom", false}, {"/dev/tty", false},
	{"/dev/console", false}, {"/dev/core", false},
	{"/dev/stdin", false}, {"/dev/stdout", false}, {"/dev/stderr", false},
	{"/dev/ptmx", false},
	{"/dev/fd", true}, {"/dev/pts", true}, {"/dev/shm", true},
}

// IsDevNode reports whether p, a clean absolute path, is a node of DevNodes
// or is below a Subtree node.
func IsDevNode(p string) bool {
	for _, n := range DevNodes {
		if p == n.Path || (n.Subtree && inside(p, n.Path)) {
			return true
		}
	}
	return false
}

// typeName describes the type of a file for messages.
func typeName(m fs.FileMode) string {
	switch {
	case m.IsDir():
		return "a directory"
	case m&fs.ModeSocket != 0:
		return "a socket"
	case m&fs.ModeNamedPipe != 0:
		return "a FIFO"
	case m&fs.ModeDevice != 0 && m&fs.ModeCharDevice != 0:
		return "a character device"
	case m&fs.ModeDevice != 0:
		return "a block device"
	}
	return "a regular file"
}

// checkType applies the device rules and then the overlay type rule to one
// entry, from the Lstat of its resolved source. It reports whether the source
// is a device and whether it is a block device. It opens nothing.
func checkType(e ResolvedMount, fi fs.FileInfo) (device, block bool, err error) {
	m := fi.Mode()
	device = m&fs.ModeDevice != 0
	block = device && m&fs.ModeCharDevice == 0
	what := typeName(m)
	switch {
	case e.Mode == ModeDev && !device && m.IsDir():
		return false, false, fmt.Errorf("mount %q: dev needs a device node, and this is a directory; add one entry per device, e.g. \"%s/NAME: dev\"", e.Path, e.Dest)
	case e.Mode == ModeDev && !device:
		return false, false, fmt.Errorf("mount %q: dev needs a device node, and this is %s; use ro, rw, overlay or hide", e.Path, what)
	case e.Mode != ModeDev && device:
		return false, false, fmt.Errorf("mount %q: %s can only be mounted with dev; write \"%s: dev\"", e.Path, what, e.Path)
	case e.Mode == ModeOverlay && !m.IsDir() && !m.IsRegular():
		return false, false, fmt.Errorf("mount %q: overlay needs a regular file or a directory, and this is %s; use ro, rw or hide", e.Path, what)
	}
	return device, block, nil
}
