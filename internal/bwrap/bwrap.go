// Package bwrap turns a spec.Spec into the argument list of bubblewrap and
// the extra file descriptors it needs, prints that list for --dry-run, and
// checks bubblewrap's version and setuid bit. It imports only the standard
// library and internal/spec.
//
// Descriptor 3 is reserved for the control channel, which the caller passes
// as ExtraFiles[0]. The data descriptors returned by Args follow it: file i
// becomes descriptor 4+i in bubblewrap, so the caller passes them as
// ExtraFiles[1:], in order.
package bwrap

import (
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/r4d01/masen/internal/spec"
)

const (
	// ControlFD is the descriptor of the control channel in the sandbox.
	ControlFD = 3
	// firstDataFD is the descriptor of the first data file.
	firstDataFD = 4
)

// sshConfigHead is the start of the generated ssh_config; the host's file
// follows it, with its Include lines dropped.
const sshConfigHead = "Host *\n  ProxyCommand " + spec.MasenDest + " __connect %h %p\n\n"

// Args returns the bubblewrap arguments (without the "bwrap" word) and the
// data files whose descriptors they name. The caller closes the files after
// starting bubblewrap. On error no file stays open.
func Args(s spec.Spec, cwd string, program []string) (argv []string, files []*os.File, err error) {
	if len(program) == 0 {
		return nil, nil, fmt.Errorf("no program to run")
	}
	defer func() {
		if err != nil {
			for _, f := range files {
				f.Close()
			}
			argv, files = nil, nil
		}
	}()
	a := func(x ...string) { argv = append(argv, x...) }

	a("--unshare-all", "--die-with-parent", "--new-session", "--clearenv")
	for _, v := range s.Env {
		a("--setenv", v.Name, v.Value)
	}
	a("--tmpfs", "/tmp", "--tmpfs", "/run", "--dev", "/dev", "--proc", "/proc")

	var remount []string
	for _, m := range s.Mounts {
		margs, mfiles, ro, err := mountArgs(m, s.Home, len(files))
		if err != nil {
			return nil, files, fmt.Errorf("mount %s: %w", m.Dest, err)
		}
		a(margs...)
		files = append(files, mfiles...)
		if ro {
			remount = append(remount, m.Dest)
		}
	}

	slices.SortStableFunc(remount, func(x, y string) int {
		if dx, dy := depth(x), depth(y); dx != dy {
			return dy - dx
		}
		return strings.Compare(x, y)
	})
	for _, p := range remount {
		a("--remount-ro", p)
	}

	a("--chdir", cwd, spec.MasenDest, "__init", "--")
	a(program...)
	return argv, files, nil
}

// mountArgs returns the arguments for one mount and the data files they name;
// the first file gets descriptor firstDataFD+fileCount. remountRO reports
// that Dest is a hidden folder that must be remounted read-only at the end.
// The error does not name the mount; the caller adds that.
func mountArgs(m spec.Mount, home string, fileCount int) (argv []string, files []*os.File, remountRO bool, err error) {
	// dataArg opens a data file and returns its descriptor number as an argument.
	dataArg := func(f *os.File, e error) (string, error) {
		if e != nil {
			return "", e
		}
		files = append(files, f)
		return strconv.Itoa(firstDataFD + fileCount + len(files) - 1), nil
	}

	switch {
	case m.Symlink != "":
		return []string{"--symlink", m.Symlink, m.Dest}, nil, false, nil
	case m.Generated:
		fd, err := dataArg(generatedConfig(m.Source))
		if err != nil {
			return nil, nil, false, err
		}
		return []string{"--ro-bind-data", fd, m.Dest}, files, false, nil
	case m.SelfBind:
		// Only the modes that give the sandbox something to write to.
		switch m.Mode {
		case spec.ModeRW:
			return []string{"--bind", m.Source, m.Dest}, nil, false, nil
		case spec.ModeOverlay:
			return []string{"--overlay-src", m.Source, "--tmp-overlay", m.Dest}, nil, false, nil
		}
		return nil, nil, false, fmt.Errorf("a self-bind cannot have mode %q", m.Mode)
	case m.Dest == home && m.Origin == spec.OriginDefault && m.Mode == spec.ModeHide && !m.Replaced:
		return []string{"--tmpfs", m.Dest}, nil, false, nil
	}

	switch m.Mode {
	case spec.ModeRO:
		return []string{"--ro-bind", m.Source, m.Dest}, nil, false, nil
	case spec.ModeRW:
		return []string{"--bind", m.Source, m.Dest}, nil, false, nil
	case spec.ModeDev:
		return []string{"--dev-bind", m.Source, m.Dest}, nil, false, nil
	case spec.ModeOverlay:
		if m.Dir {
			return []string{"--overlay-src", m.Source, "--tmp-overlay", m.Dest}, nil, false, nil
		}
		fd, err := dataArg(openOverlayFile(m.Source))
		if err != nil {
			return nil, nil, false, err
		}
		return []string{"--bind-data", fd, m.Dest}, files, false, nil
	case spec.ModeHide:
		if m.Dir {
			return []string{"--tmpfs", m.Dest}, nil, true, nil
		}
		fd, err := dataArg(emptyPipe())
		if err != nil {
			return nil, nil, false, err
		}
		return []string{"--ro-bind-data", fd, m.Dest}, files, false, nil
	}
	return nil, nil, false, fmt.Errorf("unknown mode %q", m.Mode)
}

func depth(p string) int { return strings.Count(path.Clean(p), "/") }

// openOverlayFile opens a host file for an overlay mount the way profiles are
// opened: without following a symlink, without blocking on a FIFO and without
// becoming the controlling terminal. A source that is not a regular file when
// it is opened (spec checked it earlier) is refused unread. The descriptor is
// made blocking again before it goes to bubblewrap.
func openOverlayFile(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, syscall.ELOOP) || errors.Is(err, syscall.ENOENT) {
			return nil, fmt.Errorf("%s: changed while being checked", path)
		}
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if !st.Mode().IsRegular() {
		f.Close()
		return nil, fmt.Errorf("%s: changed while being checked", path)
	}
	if err := syscall.SetNonblock(int(f.Fd()), false); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
