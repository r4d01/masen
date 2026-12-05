package control

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// Pair creates the control socketpair. Both ends start close-on-exec. The
// sandbox end becomes inheritable when it is passed through
// exec.Cmd.ExtraFiles, which dup2s it into the child without FD_CLOEXEC; it
// then stays open across the exec of bwrap and of `__init`. `__init` calls
// SetCloexec on it first, so the program it starts doesn't inherit it.
func Pair() (host, sandbox *os.File, err error) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_SEQPACKET|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("control: socketpair: %w", err)
	}
	return os.NewFile(uintptr(fds[0]), "control-host"),
		os.NewFile(uintptr(fds[1]), "control-sandbox"), nil
}

// SetCloexec sets FD_CLOEXEC on fd.
func SetCloexec(fd int) error {
	flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0)
	if err != nil {
		return fmt.Errorf("control: F_GETFD: %w", err)
	}
	if _, err := unix.FcntlInt(uintptr(fd), unix.F_SETFD, flags|unix.FD_CLOEXEC); err != nil {
		return fmt.Errorf("control: F_SETFD: %w", err)
	}
	return nil
}
