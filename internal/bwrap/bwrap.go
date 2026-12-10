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
	"sort"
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
	// data adds a descriptor and returns its number as an argument.
	data := func(f *os.File, e error) (string, error) {
		if e != nil {
			return "", e
		}
		files = append(files, f)
		return strconv.Itoa(firstDataFD + len(files) - 1), nil
	}

	a("--unshare-all", "--die-with-parent", "--new-session", "--clearenv")
	for _, v := range s.Env {
		a("--setenv", v.Name, v.Value)
	}
	a("--tmpfs", "/tmp", "--tmpfs", "/run", "--dev", "/dev", "--proc", "/proc")

	var remount []string
	for _, m := range s.Mounts {
		switch {
		case m.Symlink != "":
			a("--symlink", m.Symlink, m.Dest)
		case m.Generated:
			fd, e := data(generatedConfig(m.Source))
			if e != nil {
				return nil, files, fmt.Errorf("mount %s: %v", m.Dest, e)
			}
			a("--ro-bind-data", fd, m.Dest)
		case m.SelfBind:
			switch m.Mode {
			case spec.ModeRW:
				a("--bind", m.Source, m.Dest)
			case spec.ModeOverlay:
				a("--overlay-src", m.Source, "--tmp-overlay", m.Dest)
			default:
				return nil, files, fmt.Errorf("mount %s: a self-bind cannot have mode %q", m.Dest, m.Mode)
			}
		case m.Dest == s.Home && m.Origin == spec.OriginDefault && m.Mode == spec.ModeHide && !m.Replaced:
			a("--tmpfs", m.Dest)
		default:
			switch m.Mode {
			case spec.ModeRO:
				a("--ro-bind", m.Source, m.Dest)
			case spec.ModeRW:
				a("--bind", m.Source, m.Dest)
			case spec.ModeDev:
				a("--dev-bind", m.Source, m.Dest)
			case spec.ModeOverlay:
				if m.Dir {
					a("--overlay-src", m.Source, "--tmp-overlay", m.Dest)
					break
				}
				fd, e := data(openOverlayFile(m.Source))
				if e != nil {
					return nil, files, fmt.Errorf("mount %s: %v", m.Dest, e)
				}
				a("--bind-data", fd, m.Dest)
			case spec.ModeHide:
				if m.Dir {
					a("--tmpfs", m.Dest)
					remount = append(remount, m.Dest)
					break
				}
				fd, e := data(emptyPipe())
				if e != nil {
					return nil, files, fmt.Errorf("mount %s: %v", m.Dest, e)
				}
				a("--ro-bind-data", fd, m.Dest)
			default:
				return nil, files, fmt.Errorf("mount %s: unknown mode %q", m.Dest, m.Mode)
			}
		}
	}

	sort.SliceStable(remount, func(i, j int) bool {
		di, dj := depth(remount[i]), depth(remount[j])
		if di != dj {
			return di > dj
		}
		return remount[i] < remount[j]
	})
	for _, p := range remount {
		a("--remount-ro", p)
	}

	a("--chdir", cwd, spec.MasenDest, "__init", "--")
	a(program...)
	return argv, files, nil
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
