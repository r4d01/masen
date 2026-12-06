// Package sandboxinit is the sandbox init (role __init). bwrap starts it as
// `masen __init -- <binary> [args...]`.
//
// Descriptors: the control channel's sandbox end is fd 3 (the first entry of
// ExtraFiles in the host, see bwrap.ControlFD; this package can't import bwrap,
// so it declares its own constant and a host test checks that they agree).
// The first step is to mark it close-on-exec, so the program never inherits
// it; every other descriptor above 3 is marked close-on-exec too, so the
// program gets only 0, 1 and 2.
//
// Terminal: when one of stdin, stdout or stderr is a terminal, init makes it
// the controlling terminal (TIOCSCTTY) and starts the program as the
// foreground process group of that terminal. Otherwise the program only gets
// its own process group.
//
// Exit codes: 125 for init's own failures, 127 when the program isn't found,
// 126 when it can't be executed, 128+N when it is killed by signal N, and
// otherwise the program's own exit code.
package sandboxinit

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"strconv"
	"syscall"

	"github.com/r4d01/masen/internal/control"
	"golang.org/x/sys/unix"
)

// controlFD is the control channel's sandbox end. Keep in step with
// bwrap.ControlFD.
const controlFD = 3

// listenAddr is where the relay listens. Tests override it.
var listenAddr = "127.0.0.1:3128"

const usage = "usage: masen __init -- <binary> [args...]"

func fail(format string, a ...any) int {
	fmt.Fprintf(os.Stderr, "masen: init: "+format+"\n", a...)
	return 125
}

// Main runs the role and returns the exit code.
func Main(args []string) int {
	if len(args) < 4 || args[1] != "__init" || args[2] != "--" {
		fmt.Fprintln(os.Stderr, usage)
		return 125
	}
	prog := args[3:]

	if err := control.SetCloexec(controlFD); err != nil {
		return fail("%v", err)
	}
	if err := unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0); err != nil {
		return fail("prctl: %v", err)
	}
	if err := cloexecAbove(controlFD); err != nil {
		return fail("%v", err)
	}
	sb, err := control.NewSandboxFD(controlFD)
	if err != nil {
		return fail("%v", err)
	}
	tty := -1
	for fd := 0; fd <= 2; fd++ {
		if _, err := unix.IoctlGetTermios(fd, unix.TCGETS); err == nil {
			tty = fd
			break
		}
	}
	if tty >= 0 {
		if err := takeTerminal(tty); err != nil {
			return fail("controlling terminal: %v", err)
		}
	}
	l, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return fail("%v", err)
	}
	go Relay(l, sb)

	if err := sb.SendStarted(); err != nil {
		return fail("%v", err)
	}
	return runProgram(sb, prog, tty)
}

// cloexecAbove marks every descriptor above n close-on-exec.
func cloexecAbove(n int) error {
	if unix.CloseRange(uint(n+1), ^uint(0), unix.CLOSE_RANGE_CLOEXEC) == nil {
		return nil
	}
	ents, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return err
	}
	for _, e := range ents {
		fd, err := strconv.Atoi(e.Name())
		if err != nil || fd <= n {
			continue
		}
		unix.CloseOnExec(fd) // the directory's own descriptor may already be gone
	}
	return nil
}

// takeTerminal makes fd the controlling terminal. When init isn't a session
// leader the ioctl fails; that is fine if fd already is the controlling
// terminal of the session.
func takeTerminal(fd int) error {
	err := unix.IoctlSetInt(fd, unix.TIOCSCTTY, 0)
	if err == nil {
		return nil
	}
	if _, err2 := unix.IoctlGetInt(fd, unix.TIOCGPGRP); err2 == nil {
		return nil
	}
	return err
}

func runProgram(sb *control.Sandbox, prog []string, tty int) int {
	path, err := exec.LookPath(prog[0])
	if err != nil {
		return startFailure(prog[0], err)
	}
	cmd := &exec.Cmd{
		Path:   path,
		Args:   prog,
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		SysProcAttr: &syscall.SysProcAttr{
			Setpgid: true,
		},
	}
	if tty >= 0 {
		cmd.SysProcAttr.Foreground = true
		cmd.SysProcAttr.Ctty = tty
	}
	if err := cmd.Start(); err != nil {
		return startFailure(prog[0], err)
	}
	pgid := cmd.Process.Pid
	go func() {
		for {
			sig, err := sb.RecvSignal()
			if err != nil {
				syscall.Kill(-pgid, syscall.SIGKILL)
				return
			}
			syscall.Kill(-pgid, syscall.Signal(sig))
		}
	}()

	cmd.Wait()
	ws := cmd.ProcessState.Sys().(syscall.WaitStatus)
	if ws.Signaled() {
		return 128 + int(ws.Signal())
	}
	return ws.ExitStatus()
}

func startFailure(name string, err error) int {
	fmt.Fprintf(os.Stderr, "masen: %s: %v\n", name, err)
	switch {
	case errors.Is(err, exec.ErrNotFound), errors.Is(err, fs.ErrNotExist):
		return 127
	default:
		return 126
	}
}
