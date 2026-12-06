package spec

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"
)

// link is a symlink found on the way to a configured path.
type link struct {
	lit    string // its path as written (clean, absolute)
	phys   string // its place on the host: resolved parent plus name
	target string
}

// walk Lstats every component of p from "/", failing if one is missing, and
// returns the symlinks on the way (including p itself).
func walk(f fsys, p string) ([]link, error) {
	var links []link
	cur := "/"
	for _, c := range strings.Split(p, "/") {
		if c == "" {
			continue
		}
		next := path.Join(cur, c)
		fi, err := f.Lstat(next)
		if err != nil {
			if os.IsNotExist(err) {
				return nil, fmt.Errorf("%s does not exist", next)
			}
			return nil, err
		}
		if fi.Mode()&fs.ModeSymlink != 0 {
			parent, err := f.EvalSymlinks(cur)
			if err != nil {
				return nil, err
			}
			t, err := f.Readlink(next)
			if err != nil {
				return nil, err
			}
			links = append(links, link{lit: next, phys: path.Join(parent, c), target: t})
		}
		cur = next
	}
	return links, nil
}

// checkLinks refuses a symlink that lies inside one of the writable roots,
// because the agent could have planted it.
func checkLinks(entry string, links []link, roots []string) error {
	for _, l := range links {
		for _, r := range roots {
			if inside(l.lit, r) || inside(l.phys, r) {
				return fmt.Errorf("%s: %s is a symlink to %s inside the writable folder %s; "+
					"remove the symlink or mount the target path directly", entry, l.lit, l.target, r)
			}
		}
	}
	return nil
}
