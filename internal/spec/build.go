package spec

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"
)

// hiddenEtc is the built-in list of /etc entries that masen hides when they
// exist on the host. An entry that ends in "*_key" is a glob.
var hiddenEtc = []string{
	"/etc/environment", "/etc/environment.d",
	"/etc/machine-id", "/etc/hostid",
	"/etc/fstab", "/etc/crypttab",
	"/etc/subuid", "/etc/subgid",
	"/etc/ssh/ssh_host_*_key",
	"/etc/NetworkManager/system-connections", "/etc/wpa_supplicant",
}

// sysDirs are the system directories that masen copies as they are on the host.
var sysDirs = []string{"/bin", "/sbin", "/lib", "/lib64", "/lib32", "/libx32"}

// MasenDest is where the masen binary is inside the sandbox.
const MasenDest = "/run/masen/masen"

// Build resolves and checks the sandbox spec.
func Build(in Input) (Spec, error) {
	f := in.fs
	if f == nil {
		f = hostFS{}
	}
	host := hostEnv(in.Env)
	home, ok := host["HOME"]
	if !ok || !path.IsAbs(home) {
		return Spec{}, fmt.Errorf("HOME must be set to an absolute path")
	}
	home = path.Clean(home)
	if home != in.Prepared.Home {
		return Spec{}, fmt.Errorf("the project file was prepared for the home directory %q, not %q", in.Prepared.Home, home)
	}
	cwd := in.Prepared.Cwd
	if in.Masen == "" {
		return Spec{}, fmt.Errorf("the path of the masen executable is missing")
	}

	ports, err := appendPorts(slices.Clone(in.Prepared.Ports), in.CLIPorts, OriginCLI)
	if err != nil {
		return Spec{}, err
	}

	// 1. Add the --mount entries to the prepared mounts. Parse them, expand them,
	// refuse the bad ones and remove the duplicates.
	start := in.Start
	if start == "" {
		start = cwd
	}
	entries, err := resolveMounts(in.Prepared.Mounts, in.CLI, OriginCLI, home, start)
	if err != nil {
		return Spec{}, err
	}

	// 2. Check that each path exists. Find the symlinks and the sources.
	cwdSrc, err := f.EvalSymlinks(cwd)
	if err != nil {
		return Spec{}, fmt.Errorf("working directory %s: %v", cwd, err)
	}
	roots := []string{cwd, cwdSrc}
	resolved := make([]hostMount, len(entries))
	for i, e := range entries {
		var src string
		var fi fs.FileInfo
		var checks []spellingLinks
		for j, sp := range e.Spellings {
			s, info, links, err := resolveSpelling(f, e, sp)
			if err != nil {
				return Spec{}, NameProfile(sp.Origin, err)
			}
			if err := checkAmbiguous(sp, s, start, cwd, cwdSrc); err != nil {
				return Spec{}, err
			}
			if j == 0 {
				src, fi = s, info
			}
			checks = append(checks, spellingLinks{sp, links})
		}
		if e.Mode == ModeRW {
			roots = append(roots, e.Dest, src)
		}
		resolved[i] = hostMount{
			entry: e, info: fi, checks: checks,
			mount: Mount{
				Dest: e.Dest, Source: src, Mode: e.Mode, Origin: e.Origin,
				Dir: fi.IsDir(), Socket: fi.Mode()&fs.ModeSocket != 0,
			},
		}
	}
	for _, r := range resolved {
		for _, c := range r.checks {
			if err := checkLinks(fmt.Sprintf("mount %q", c.spelling.Path), r.entry.Dest, c.links, roots); err != nil {
				return Spec{}, NameProfile(c.spelling.Origin, err)
			}
		}
	}

	// byDest holds the index in mounts of each configured mount. The indexes
	// are valid only until the sort at the end.
	byDest := map[string]int{}
	var mounts []Mount
	for _, r := range resolved {
		dev, block, err := checkType(r.entry, r.info)
		if err != nil {
			return Spec{}, NameProfile(r.entry.Origin, err)
		}
		r.mount.Device, r.mount.Block = dev, block
		byDest[r.mount.Dest] = len(mounts)
		mounts = append(mounts, r.mount)
	}

	// 3. Add the defaults. An entry at the same path replaces a default.
	defaults, err := defaultMounts(f, home, cwd, cwdSrc, in.Masen)
	if err != nil {
		return Spec{}, err
	}
	for _, d := range defaults {
		if i, ok := byDest[d.Dest]; ok {
			mounts[i].Replaced = true
			mounts[i].Hidden = d.Hidden
			continue
		}
		mounts = append(mounts, d)
	}
	mounts = append(mounts, selfBinds(mounts)...)
	sort.SliceStable(mounts, func(i, j int) bool {
		di, dj := depth(mounts[i].Dest), depth(mounts[j].Dest)
		if di != dj {
			return di < dj
		}
		return mounts[i].Dest < mounts[j].Dest
	})

	vars, unset := buildEnv(in.Env, in.Prepared.EnvKeys, home, cwd)
	return Spec{Home: home, Mounts: mounts, Ports: ports, Env: vars, Unset: unset, Allow: in.Prepared.Allow}, nil
}

// checkAmbiguous refuses a relative --mount path when the start directory and
// the working directory are different and the path is the start directory or
// contains it. Then "." could mean each of the two directories. src is the
// host file that the path resolved to.
func checkAmbiguous(sp Spelling, src, start, cwd, cwdSrc string) error {
	if sp.Origin != OriginCLI || start == cwd || start == cwdSrc {
		return nil
	}
	if path.IsAbs(sp.Path) || strings.HasPrefix(sp.Path, "~") {
		return nil
	}
	if src != start && !strings.HasPrefix(start, strings.TrimSuffix(src, "/")+"/") {
		return nil
	}
	return fmt.Errorf("mount %q is the start directory %s or contains it, and the working directory is %s. "+
		"To set the mode of the working directory, use --workdir PATH:MODE. "+
		"To mount this directory, use its absolute path %s", sp.Path, start, cwd, src)
}

// hostMount is one mount entry with the host file that it resolved to and the
// symlinks that the resolution of each spelling met.
type hostMount struct {
	entry  ResolvedMount
	info   fs.FileInfo
	checks []spellingLinks
	mount  Mount
}

// spellingLinks is the symlinks that the resolution of one spelling met.
type spellingLinks struct {
	spelling Spelling
	links    []link
}

// resolveSpelling resolves one spelling of a mount on the host. If the
// spelling has "..", it also resolves the clean destination. The two must give
// the same file, because the mount binds the clean destination. The links
// are those of both resolutions.
func resolveSpelling(f fsys, e ResolvedMount, sp Spelling) (string, fs.FileInfo, []link, error) {
	src, fi, links, err := resolve(f, sp.Abs)
	if err != nil {
		var ne notExistError
		if errors.As(err, &ne) {
			return "", nil, nil, missingError(sp, err)
		}
		return "", nil, nil, fmt.Errorf("mount %q: %v", sp.Path, err)
	}
	if !hasDotDot(sp.Abs) {
		return src, fi, links, nil
	}
	direct, _, directLinks, err := resolve(f, e.Dest)
	var ne notExistError
	var nd notDirError
	if errors.As(err, &ne) || errors.As(err, &nd) || (err == nil && direct != src) {
		return "", nil, nil, fmt.Errorf("mount %q changes target after cleaning. Use the direct path", sp.Path)
	}
	if err != nil {
		return "", nil, nil, fmt.Errorf("mount %q: %v", sp.Path, err)
	}
	return src, fi, append(links, directLinks...), nil
}

func defaultMounts(f fsys, home, cwd, cwdSrc, masen string) ([]Mount, error) {
	var ms []Mount
	// The home directory is an empty in-memory directory. The working directory is rw.
	// If they have the same path, the working directory wins.
	if home != cwd {
		ms = append(ms, Mount{Dest: home, Mode: ModeHide, Dir: true})
	}
	ms = append(ms, Mount{Dest: cwd, Source: cwdSrc, Mode: ModeRW, Dir: true})
	ms = append(ms, Mount{Dest: MasenDest, Source: masen, Mode: ModeRO})

	for _, d := range []string{"/usr", "/etc"} {
		fi, err := f.Lstat(d)
		if err != nil {
			continue // the host has no such file: skipped
		}
		if fi.Mode()&fs.ModeSymlink != 0 {
			src, err := f.EvalSymlinks(d)
			if err != nil {
				continue
			}
			ms = append(ms, Mount{Dest: d, Source: src, Mode: ModeRO, Dir: true})
			continue
		}
		ms = append(ms, Mount{Dest: d, Source: d, Mode: ModeRO, Dir: fi.IsDir()})
	}
	for _, d := range sysDirs {
		fi, err := f.Lstat(d)
		if err != nil {
			continue
		}
		if fi.Mode()&fs.ModeSymlink != 0 {
			t, err := f.Readlink(d)
			if err != nil {
				return nil, err
			}
			ms = append(ms, Mount{Dest: d, Mode: ModeRO, Symlink: t})
			continue
		}
		ms = append(ms, Mount{Dest: d, Source: d, Mode: ModeRO, Dir: fi.IsDir()})
	}

	for _, h := range hiddenEtc {
		paths := []string{h}
		if strings.Contains(h, "*") {
			var err error
			if paths, err = f.Glob(h); err != nil {
				return nil, err
			}
		}
		for _, p := range paths {
			fi, err := f.Lstat(p)
			if err != nil {
				continue
			}
			ms = append(ms, Mount{Dest: p, Source: p, Mode: ModeHide, Dir: fi.IsDir(), Hidden: true})
		}
	}

	if fi, err := f.Lstat("/etc/ssh/ssh_config"); err == nil {
		ms = append(ms, Mount{Dest: "/etc/ssh/ssh_config", Source: "/etc/ssh/ssh_config", Mode: ModeRO, Dir: fi.IsDir(), Generated: true})
	}
	return ms, nil
}

// selfBinds returns, for each mount inside a directory mount, a self-bind of each
// directory between the parent and the mount. The agent cannot rename these
// directories away. The parent is the nearest enclosing directory mount of any mode.
// Self-binds are made only under an rw or overlay parent, because a writable
// self-bind under a ro or hide parent would undo it. The function runs before
// any self-bind exists, so it never chooses a self-bind as a parent.
func selfBinds(mounts []Mount) []Mount {
	have := map[string]bool{}
	for _, m := range mounts {
		have[m.Dest] = true
	}
	var out []Mount
	for _, m := range mounts {
		var w *Mount
		for i := range mounts {
			p := &mounts[i]
			if p.Dir && inside(m.Dest, p.Dest) && (w == nil || depth(p.Dest) > depth(w.Dest)) {
				w = p
			}
		}
		if w == nil || !w.Mode.writable() {
			continue
		}
		for d := path.Dir(m.Dest); d != w.Dest && !have[d]; d = path.Dir(d) {
			have[d] = true
			rel := strings.TrimPrefix(d, w.Dest)
			out = append(out, Mount{Dest: d, Source: w.Source + rel, Mode: w.Mode, Origin: OriginDefault, Dir: true, SelfBind: true})
		}
	}
	return out
}

// NameProfile adds the name of the profile to the error of a mount, if the mount
// comes from a profile. It is the only function that adds this prefix.
func NameProfile(o Origin, err error) error {
	if o.kind != kindProfile {
		return err
	}
	return fmt.Errorf("%s: %w", o, err)
}

// missingError is the error for a mount whose source is missing. The text
// depends on the origin of the spelling. It suggests a directory only when the
// path ends in a slash. The caller adds the name of the profile.
func missingError(sp Spelling, err error) error {
	dir := strings.HasSuffix(sp.Path, "/")
	switch {
	case sp.Origin.kind == kindProfile:
		fix := "Check the path"
		if dir {
			fix = "Create the directory"
		}
		return fmt.Errorf("mount %q: %v. %s or update the profile with masen --edit", sp.Path, err, fix)
	case sp.Origin == OriginCLI:
		return fmt.Errorf("mount %q: %v; %s, or fix or drop this --mount", sp.Path, err, createText(dir))
	}
	return fmt.Errorf("mount %q: %v; %s, or fix the entry with masen --edit", sp.Path, err, createText(dir))
}

func createText(dir bool) string {
	if dir {
		return "create the directory"
	}
	return "create it"
}
