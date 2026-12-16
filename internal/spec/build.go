package spec

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
)

// hiddenEtc is the built-in list of /etc entries that are hidden when they
// exist on the host. Entries ending in "*_key" are globs.
var hiddenEtc = []string{
	"/etc/environment", "/etc/environment.d",
	"/etc/machine-id", "/etc/hostid",
	"/etc/fstab", "/etc/crypttab",
	"/etc/subuid", "/etc/subgid",
	"/etc/ssh/ssh_host_*_key",
	"/etc/NetworkManager/system-connections", "/etc/wpa_supplicant",
}

// sysDirs are the system folders that are copied as they are on the host.
var sysDirs = []string{"/bin", "/sbin", "/lib", "/lib64", "/lib32", "/libx32"}

// MasenDest is where the masen binary appears inside the sandbox.
const MasenDest = "/run/masen/masen"

type userEntry struct {
	MountEntry
	origin Origin
	dest   string
}

// Build resolves and checks the sandbox spec.
func Build(in Input) (Spec, error) {
	f := in.fs
	if f == nil {
		f = rootFS{}
	}
	home, ok := lookupEnv(in.Env, "HOME")
	if !ok || !path.IsAbs(home) {
		return Spec{}, fmt.Errorf("HOME must be set to an absolute path")
	}
	home = path.Clean(home)
	cwd := in.Cwd
	if !path.IsAbs(cwd) {
		return Spec{}, fmt.Errorf("the current folder %q is not an absolute path", cwd)
	}
	cwd = path.Clean(cwd)
	if in.Masen == "" {
		return Spec{}, fmt.Errorf("the path of the masen executable is missing")
	}

	ports, err := parsePorts(in.Ports, in.CLIPorts)
	if err != nil {
		return Spec{}, err
	}

	if err := checkIDEClash(in.IDE, ports); err != nil {
		return Spec{}, err
	}

	// 1. Parse, expand, refuse and de-duplicate.
	var entries []userEntry
	byDest := map[string]userEntry{}
	sources := []struct {
		list   []MountEntry
		origin Origin
	}{{in.Profile, OriginProfile}, {in.CLI, OriginCLI}}
	if in.IDE != nil && needsIDEMount(path.Clean(in.IDEDir), [][]MountEntry{in.Profile, in.CLI}, home, cwd) {
		sources = append(sources, struct {
			list   []MountEntry
			origin Origin
		}{[]MountEntry{{in.IDEDir, ModeRO}}, OriginIDE})
	}
	for _, src := range sources {
		for _, e := range src.list {
			mode, err := ParseMode(string(e.Mode))
			if err != nil {
				return Spec{}, fmt.Errorf("mount %q: %v", e.Path, err)
			}
			dest, err := expand(e.Path, home, cwd)
			if err != nil {
				return Spec{}, fmt.Errorf("mount %s", err)
			}
			if why := refusedReason(dest); why != "" {
				return Spec{}, fmt.Errorf("mount %q is refused (%s): %s", e.Path, dest, why)
			}
			if prev, dup := byDest[dest]; dup {
				return Spec{}, fmt.Errorf("mount %q (%s) and %q (%s) both resolve to %s",
					prev.Path, prev.origin, e.Path, src.origin, dest)
			}
			ue := userEntry{MountEntry{e.Path, mode}, src.origin, dest}
			byDest[dest] = ue
			entries = append(entries, ue)
		}
	}

	// 2. Existence, symlinks and sources.
	cwdSrc, err := f.EvalSymlinks(cwd)
	if err != nil {
		return Spec{}, fmt.Errorf("current folder %s: %v", cwd, err)
	}
	roots := []string{cwd, cwdSrc}
	var mounts []Mount
	infos := make([]fs.FileInfo, len(entries))
	allLinks := make([][]link, len(entries))
	for i, e := range entries {
		src, fi, links, err := resolve(f, e.dest)
		if err != nil {
			var ne notExistError
			if errors.As(err, &ne) {
				return Spec{}, fmt.Errorf("mount %q: %v; create it (for a folder: mkdir -p %s) or remove the entry", e.Path, err, e.dest)
			}
			return Spec{}, fmt.Errorf("mount %q: %v", e.Path, err)
		}
		allLinks[i] = links
		infos[i] = fi
		if e.Mode == ModeRW {
			roots = append(roots, e.dest, src)
		}
		mounts = append(mounts, Mount{
			Dest: e.dest, Source: src, Mode: e.Mode, Origin: e.origin,
			Dir: fi.IsDir(), Socket: fi.Mode()&fs.ModeSocket != 0,
		})
	}
	for i, e := range entries {
		if err := checkLinks(fmt.Sprintf("mount %q", e.Path), e.dest, allLinks[i], roots); err != nil {
			return Spec{}, err
		}
	}

	for i, e := range entries {
		dev, block, err := checkType(e, infos[i])
		if err != nil {
			return Spec{}, err
		}
		mounts[i].Device, mounts[i].Block = dev, block
	}

	// 3. Defaults, replaced by entries at the same path.
	defaults, err := defaultMounts(f, home, cwd, cwdSrc, in.Masen)
	if err != nil {
		return Spec{}, err
	}
	for _, d := range defaults {
		if _, replaced := byDest[d.Dest]; replaced {
			for i := range mounts {
				if mounts[i].Dest == d.Dest {
					mounts[i].Replaced = true
					mounts[i].Hidden = d.Hidden
				}
			}
			continue
		}
		mounts = append(mounts, d)
	}
	if in.IDEDir != "" {
		if err := checkIDEDirReadOnly(f, path.Clean(in.IDEDir), cwd, mounts, byDest); err != nil {
			return Spec{}, err
		}
	}
	mounts = append(mounts, selfBinds(mounts)...)
	sort.SliceStable(mounts, func(i, j int) bool {
		di, dj := depth(mounts[i].Dest), depth(mounts[j].Dest)
		if di != dj {
			return di < dj
		}
		return mounts[i].Dest < mounts[j].Dest
	})

	vars, unset, err := buildEnv(in.Env, in.EnvKeys, home)
	if err != nil {
		return Spec{}, err
	}
	allow, err := parseAllowList(in.Allow)
	if err != nil {
		return Spec{}, err
	}
	var window *IDE
	if in.IDE != nil {
		w := *in.IDE
		w.Dir = in.IDEDir
		window = &w
	}
	return Spec{Home: home, Mounts: mounts, Ports: ports, Env: vars, Unset: unset, Allow: allow, IDE: window}, nil
}

func defaultMounts(f fsys, home, cwd, cwdSrc, masen string) ([]Mount, error) {
	var ms []Mount
	// The home folder is an empty in-memory folder; the current folder is rw.
	// If they are the same path, the current folder wins.
	if home != cwd {
		ms = append(ms, Mount{Dest: home, Mode: ModeHide, Dir: true})
	}
	ms = append(ms, Mount{Dest: cwd, Source: cwdSrc, Mode: ModeRW, Dir: true})
	ms = append(ms, Mount{Dest: MasenDest, Source: masen, Mode: ModeRO})

	for _, d := range []string{"/usr", "/etc"} {
		fi, err := f.Lstat(d)
		if err != nil {
			continue // missing on the host: skipped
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

// selfBinds returns, for every mount nested inside a folder mount, a
// self-bind of each folder between the parent and the mount, so the agent
// can't rename them away. The parent is the nearest enclosing folder mount of
// any mode, and self-binds are made only under an rw or overlay parent: a
// writable self-bind under a ro or hide parent would undo it. It is called
// before any self-bind exists, so a self-bind is never chosen as a parent.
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
