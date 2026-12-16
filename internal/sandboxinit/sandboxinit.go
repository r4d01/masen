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
// Terminal: when one of stdin, stdout or stderr is a terminal, init starts a
// session of its own (bubblewrap's --new-session leaves init inside bubblewrap's
// session, not leading it), makes the terminal that session's controlling
// terminal (TIOCSCTTY) and starts the program as the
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

// relayPort is the port of the HTTP proxy relay on the sandbox's loopback.
const relayPort = 3128

// listenAddr is where the relay listens. Tests override it.
var listenAddr = "127.0.0.1:" + strconv.Itoa(relayPort)

const usage = "usage: masen __init [--ide-port <port>] -- <binary> [args...]"

func fail(format string, a ...any) int {
	fmt.Fprintf(os.Stderr, "masen: init: "+format+"\n", a...)
	return 125
}

// Main runs the role and returns the exit code.
func Main(args []string) int {
	idePort, prog, ok := parseArgs(args)
	if !ok {
		fmt.Fprintln(os.Stderr, usage)
		return 125
	}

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
	var il net.Listener
	if idePort != 0 {
		// Only 127.0.0.1: the extension and Claude Code connect there.
		il, err = net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(idePort)))
		if err != nil {
			return fail("%v", err)
		}
	}
	// Relay's only error is a failed Accept after setup; the program keeps
	// running without published ports, so there is nobody to report it to.
	go func() { _ = Relay(l, sb.SendConn) }()
	if il != nil {
		go func() { _ = Relay(il, sb.SendIDE) }()
	}

	if err := sb.SendStarted(); err != nil {
		return fail("%v", err)
	}
	return runProgram(sb, prog, tty)
}

// parseArgs parses `__init [--ide-port <port>] -- <binary> [args...]`. The
// port is 0 without the option.
func parseArgs(args []string) (idePort int, prog []string, ok bool) {
	if len(args) < 2 || args[1] != "__init" {
		return 0, nil, false
	}
	rest := args[2:]
	if len(rest) >= 1 && rest[0] == "--ide-port" {
		if len(rest) < 2 {
			return 0, nil, false
		}
		n, err := strconv.ParseUint(rest[1], 10, 16)
		if err != nil || n == 0 || strconv.FormatUint(n, 10) != rest[1] {
			return 0, nil, false
		}
		idePort, rest = int(n), rest[2:]
	}
	if len(rest) < 2 || rest[0] != "--" {
		return 0, nil, false
	}
	return idePort, rest[1:], true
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

// takeTerminal makes fd the controlling terminal of init's own session.
// Under bubblewrap's --new-session init is not the session leader (bubblewrap
// calls setsid itself, then forks), and TIOCSCTTY needs a session leader. So
// init starts a session of its own first; the session has no controlling
// terminal until TIOCSCTTY gives it fd, so the host's terminal never comes in.
// A failure of either step is a setup failure.
func takeTerminal(fd int) error {
	if err := becomeLeader(); err != nil {
		return err
	}
	return unix.IoctlSetInt(fd, unix.TIOCSCTTY, 0)
}

// becomeLeader makes the process a session leader. It does nothing when it
// already is one (setsid then fails with EPERM, because the process leads its
// group).
func becomeLeader() error {
	if sid, err := unix.Getsid(0); err == nil && sid == os.Getpid() {
		return nil
	}
	_, err := unix.Setsid()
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
			msg, err := sb.Recv()
			if err != nil {
				// The control channel is gone: kill the program. An error
				// means the group has already exited.
				_ = unix.Kill(-pgid, unix.SIGKILL)
				return
			}
			if msg.Inbound != nil {
				go ServeInbound(*msg.Inbound)
				continue
			}
			// An error means the group has already exited.
			_ = unix.Kill(-pgid, msg.Signal)
		}
	}()

	// Wait's error only repeats a non-zero exit, which statusCode reports.
	_ = cmd.Wait()
	return statusCode(cmd.ProcessState)
}

// statusCode is the exit code for a finished program: 128+N when signal N
// ended it, otherwise its own exit code.
func statusCode(ps *os.ProcessState) int {
	if ws, ok := ps.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal())
	}
	return ps.ExitCode()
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
