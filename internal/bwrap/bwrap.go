// Package bwrap turns a spec.Spec into the argument list of bubblewrap and the
// extra file descriptors that it needs. It also checks the version of bubblewrap
// and its setuid bit. It imports only the standard library, x/sys and internal/spec.
//
// Descriptor 3 is for the control channel. The caller passes it as
// ExtraFiles[0]. The data descriptors that Args returns follow it: file i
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
	"golang.org/x/sys/unix"
)

const (
	// ControlFD is the descriptor of the control channel in the sandbox.
	ControlFD = 3
	// firstDataFD is the descriptor of the first data file.
	firstDataFD = 4
)

// sshConfigHead is the start of the generated ssh_config. The file of the host
// follows it, with its Include lines removed.
const sshConfigHead = "Host *\n  ProxyCommand " + spec.MasenDest + " __connect %h %p\n\n"

// Args returns the bubblewrap arguments (without the "bwrap" word) and the
// data files whose descriptors they name. The caller closes the files after it
// starts bubblewrap. If there is an error, no file stays open.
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
			return nil, nil, spec.NameProfile(m.Origin, fmt.Errorf("mount %s: %w", m.Dest, err))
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
	b.add("--")
	b.add(program...)
	return b.argv, b.files, nil
}

// builder collects the arguments, the data files that they name and the
// directories that masen remounts read-only at the end.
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
	b.addData(flag, f, dest)
	return nil
}

func (b *builder) addData(flag string, f *os.File, dest string) {
	b.files = append(b.files, f)
	b.add(flag, strconv.Itoa(firstDataFD+len(b.files)-1), dest)
}

// overlayFile adds a host file that the program may change without a change on
// the host. Bubblewrap creates the copy with mode 0600. An executable source
// gets mode 0700, so the program can still run it.
func (b *builder) overlayFile(m spec.Mount) error {
	f, err := openOverlayFile(m.Source)
	if err != nil {
		return err
	}
	if executableByUs(f) {
		// --perms applies only to the next operation.
		b.add("--perms", "0700")
	}
	b.addData("--bind-data", f, m.Dest)
	return nil
}

// executableByUs reports whether the process may run the open file. It asks
// the kernel about the open file, not about a path, so a replaced path cannot
// change the answer. If the check fails, the answer is false.
func executableByUs(f *os.File) bool {
	return unix.Faccessat2(int(f.Fd()), "", unix.X_OK, unix.AT_EMPTY_PATH|unix.AT_EACCESS) == nil
}

func (b *builder) bindRW(m spec.Mount) { b.add("--bind", m.Source, m.Dest) }

func (b *builder) tmpOverlay(m spec.Mount) {
	b.add("--overlay-src", m.Source, "--tmp-overlay", m.Dest)
}

// mount adds the arguments for one mount. The error does not name the mount.
// The caller adds the name.
func (b *builder) mount(m spec.Mount) error {
	switch {
	case m.Symlink != "":
		b.add("--symlink", m.Symlink, m.Dest)
		return nil
	case m.Generated:
		return b.data("--ro-bind-data", func() (*os.File, error) { return generatedConfig(m.Source) }, m.Dest)
	case m.SelfBind:
		// Only the modes that give the sandbox a place to write.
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
		return b.overlayFile(m)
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

// openOverlayFile opens a host file for an overlay mount in the same way as
// masen opens project files: it does not follow a symlink, it does not block on a
// FIFO and it does not become the controlling terminal. It refuses, unread, a
// source that is not a regular file when masen opens it (spec checked it
// earlier). It makes the descriptor blocking again before it goes to
// bubblewrap.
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
