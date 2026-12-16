package spec

import (
	"fmt"
	"path"
	"strings"
)

// IDE is the VS Code window that the sandbox is linked to.
type IDE struct {
	Dir  string // the lock folder; set by Build from Input.IDEDir
	Lock string // the chosen lock file
	Port uint16
}

// checkIDEClash refuses a ports or --port entry whose sandbox port is the
// window's port: both need the sandbox's 127.0.0.1:<port>.
func checkIDEClash(ide *IDE, ports []Port) error {
	if ide == nil {
		return nil
	}
	for _, p := range ports {
		if p.SandboxPort == ide.Port {
			return fmt.Errorf("port %q: sandbox port %d is the VS Code window's port (claude: ide, %s); "+
				"let the program listen on another port, or set ide to false", p.Entry, ide.Port, ide.Lock)
		}
	}
	return nil
}

// needsIDEMount reports whether no user entry has dir or a folder above it as
// its destination. An entry that doesn't expand is left to Build's own error.
func needsIDEMount(dir string, lists [][]MountEntry, home, cwd string) bool {
	for _, list := range lists {
		for _, e := range list {
			if dest, err := expand(e.Path, home, cwd); err == nil && (dest == dir || inside(dir, dest)) {
				return false
			}
		}
	}
	return true
}

// checkIDEDirReadOnly refuses a lock folder that the sandbox could write. A
// lock file's name decides which host port a later run connects to, so a
// program there must never be able to plant one.
func checkIDEDirReadOnly(f fsys, dir, cwd string, mounts []Mount, byDest map[string]userEntry) error {
	through := "the current folder " + cwd
	// The current folder covering the lock folder is refused whatever mounts
	// lie below it: the program works in that folder.
	if dir != cwd && !inside(dir, cwd) {
		rw := writableThrough(mounts, dir, resolveAsFarAsItExists(f, dir))
		if rw == nil {
			return nil
		}
		if e, ok := byDest[rw.Dest]; ok {
			through = fmt.Sprintf("%q (%s, rw)", e.Path, e.origin)
		}
	}
	return fmt.Errorf("claude: ide: %s would be writable inside the sandbox through %s; "+
		"a program there could plant a lock file that a later run follows; "+
		"mount %s ro, overlay or hide, or set ide to false", dir, through, dir)
}

// writableThrough returns an rw mount through which the sandbox could write
// dir (resolved is dir with its symlinks resolved): the nearest mount at or
// above dir; an rw mount below it; or an rw mount whose source holds the
// resolved folder, reached at its place under that mount unless a nearer mount
// covers it there.
func writableThrough(mounts []Mount, dir, resolved string) *Mount {
	if m := writableAt(mounts, dir); m != nil {
		return m
	}
	for i := range mounts {
		m := &mounts[i]
		if m.SelfBind || m.Mode != ModeRW {
			continue
		}
		if inside(m.Dest, dir) {
			return m
		}
		if m.Source == "" {
			continue
		}
		if inside(m.Source, resolved) {
			return m
		}
		if resolved == m.Source || inside(resolved, m.Source) {
			if writableAt(mounts, path.Join(m.Dest, strings.TrimPrefix(resolved, m.Source))) != nil {
				return m
			}
		}
	}
	return nil
}

// writableAt returns the nearest mount at or above p, by destination, when it
// is rw, and nil otherwise.
func writableAt(mounts []Mount, p string) *Mount {
	var near *Mount
	for i := range mounts {
		m := &mounts[i]
		if m.SelfBind || !(m.Dest == p || (m.Dir && inside(p, m.Dest))) {
			continue
		}
		if near == nil || depth(m.Dest) > depth(near.Dest) {
			near = m
		}
	}
	if near != nil && near.Mode == ModeRW {
		return near
	}
	return nil
}

// resolveAsFarAsItExists resolves the symlinks in p, as far as p exists, and
// appends the rest as written.
func resolveAsFarAsItExists(f fsys, p string) string {
	for q := p; ; q = path.Dir(q) {
		if r, err := f.EvalSymlinks(q); err == nil {
			return path.Join(r, strings.TrimPrefix(p, q))
		}
		if q == "/" {
			return p
		}
	}
}
