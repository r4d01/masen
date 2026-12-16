// Package bwrap turns a spec.Spec into the argument list of bubblewrap and
// the extra file descriptors it needs, and checks bubblewrap's version and setuid bit. It imports only the standard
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
func Args(s spec.Spec, cwd string, program []string) ([]string, []*os.File, error) {
	if len(program) == 0 {
		return nil, nil, fmt.Errorf("no program to run")
	}
	b := &builder{home: s.Home}

	b.add("--unshare-all", "--die-with-parent", "--new-session", "--clearenv")
	for _, v := range s.Env {
		b.add("--setenv", v.Name, v.Value)
	}
	b.add("--tmpfs", "/tmp", "--tmpfs", "/run", "--dev", "/dev", "--proc", "/proc")

	for _, m := range s.Mounts {
		if err := b.mount(m); err != nil {
			for _, f := range b.files {
				f.Close()
			}
			return nil, nil, fmt.Errorf("mount %s: %w", m.Dest, err)
		}
	}

	slices.SortStableFunc(b.remount, func(x, y string) int {
		if dx, dy := depth(x), depth(y); dx != dy {
			return dy - dx
		}
		return strings.Compare(x, y)
	})
	for _, p := range b.remount {
		b.add("--remount-ro", p)
	}

	b.add("--chdir", cwd, spec.MasenDest, "__init")
	if s.IDE != nil {
		b.add("--ide-port", strconv.Itoa(int(s.IDE.Port)))
	}
	b.add("--")
	b.add(program...)
	return b.argv, b.files, nil
}

// builder collects the arguments, the data files they name and the folders
// to remount read-only at the end.
type builder struct {
	home    string
	argv    []string
	files   []*os.File
	remount []string
}

func (b *builder) add(x ...string) { b.argv = append(b.argv, x...) }

// data opens a data file, keeps it and adds "flag <descriptor> dest".
func (b *builder) data(flag string, open func() (*os.File, error), dest string) error {
	f, err := open()
	if err != nil {
		return err
	}
	b.files = append(b.files, f)
	b.add(flag, strconv.Itoa(firstDataFD+len(b.files)-1), dest)
	return nil
}

func (b *builder) bindRW(m spec.Mount) { b.add("--bind", m.Source, m.Dest) }

func (b *builder) tmpOverlay(m spec.Mount) {
	b.add("--overlay-src", m.Source, "--tmp-overlay", m.Dest)
}

// mount adds the arguments for one mount. The error does not name the mount;
// the caller adds that.
func (b *builder) mount(m spec.Mount) error {
	switch {
	case m.Symlink != "":
		b.add("--symlink", m.Symlink, m.Dest)
		return nil
	case m.Generated:
		return b.data("--ro-bind-data", func() (*os.File, error) { return generatedConfig(m.Source) }, m.Dest)
	case m.SelfBind:
		// Only the modes that give the sandbox something to write to.
		switch m.Mode {
		case spec.ModeRW:
			b.bindRW(m)
			return nil
		case spec.ModeOverlay:
			b.tmpOverlay(m)
			return nil
		}
		return fmt.Errorf("a self-bind cannot have mode %q", m.Mode)
	case m.Dest == b.home && m.Origin == spec.OriginDefault && m.Mode == spec.ModeHide && !m.Replaced:
		b.add("--tmpfs", m.Dest)
		return nil
	}

	switch m.Mode {
	case spec.ModeRO:
		b.add("--ro-bind", m.Source, m.Dest)
	case spec.ModeRW:
		b.bindRW(m)
	case spec.ModeDev:
		b.add("--dev-bind", m.Source, m.Dest)
	case spec.ModeOverlay:
		if m.Dir {
			b.tmpOverlay(m)
			return nil
		}
		return b.data("--bind-data", func() (*os.File, error) { return openOverlayFile(m.Source) }, m.Dest)
	case spec.ModeHide:
		if m.Dir {
			b.add("--tmpfs", m.Dest)
			b.remount = append(b.remount, m.Dest)
			return nil
		}
		return b.data("--ro-bind-data", emptyPipe, m.Dest)
	default:
		return fmt.Errorf("unknown mode %q", m.Mode)
	}
	return nil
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
