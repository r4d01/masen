// Package sandboxinit is the sandbox init (role __init). bwrap starts it as
// `masen __init -- <binary> [args...]`.
//
// Descriptors: the sandbox end of the control channel is fd 3 (the first entry
// of ExtraFiles in the host, see bwrap.ControlFD). This package cannot import
// bwrap, so it declares its own constant, and a host test checks that they
// agree. First, init marks fd 3 as close-on-exec, so the program does not
// inherit it. Init also marks every other descriptor above 3 as close-on-exec,
// so the program gets only 0, 1 and 2.
//
// Terminal: only a terminal on stdin becomes the controlling terminal. Then
// init starts a session of its own. The --new-session option of bubblewrap
// leaves init inside the session of bubblewrap, and init does not lead it.
// Init makes the terminal the controlling terminal of its session (TIOCSCTTY).
// It then starts the program as the foreground process group of that terminal.
// If stdin is a pipe, a file or /dev/null, the program gets no controlling
// terminal, and an open of /dev/tty fails at once with ENXIO. So a program
// cannot wait for a secret that the host relay never sends. A stdout or stderr
// that is a terminal stays a terminal, but it is not a controlling terminal.
// The program gets only its own process group.
//
// Stops: if stdin is a terminal, init waits for the program with WUNTRACED and
// sends one stopped message to the host for each stop. The program continues
// only after a SIGCONT that the host sends through the control channel.
//
// Exit codes: 125 for failures of init, 127 when the lookup does not find the
// program, 126 when the program is found but cannot be started (for example, a
// script with a missing interpreter), and 128+N when signal N kills it.
// Otherwise the exit code is the own exit code of the program.
package sandboxinit

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"strconv"
	"syscall"

	"github.com/r4d01/masen/internal/control"
	"github.com/r4d01/masen/internal/escape"
	"golang.org/x/sys/unix"
)

// controlFD is the sandbox end of the control channel. Keep it equal to
// bwrap.ControlFD.
const controlFD = 3

// relayPort is the port of the HTTP proxy relay on the loopback of the sandbox.
const relayPort = 3128

// listenAddr is where the relay listens. Tests override it.
var listenAddr = "127.0.0.1:" + strconv.Itoa(relayPort)

const usage = "usage: masen __init -- <binary> [args...]"

func fail(format string, a ...any) int {
	fmt.Fprintf(os.Stderr, "masen: init: "+format+"\n", a...)
	return 125
}

// Main runs the role and returns the exit code.
func Main(args []string) int {
	prog, ok := parseArgs(args)
	if !ok {
		fmt.Fprintln(os.Stderr, "masen: "+usage)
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
	_, err = unix.IoctlGetTermios(0, unix.TCGETS)
	stdinIsTerminal := err == nil
	if stdinIsTerminal {
		if err := takeTerminal(0); err != nil {
			return fail("controlling terminal: %v", err)
		}
	}
	l, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return fail("%v", err)
	}
	// The only error of Relay is a failed Accept after the setup. The program
	// continues without the proxy relay (outbound connections fail). There is
	// nobody to report the error to.
	go func() { _ = Relay(l, sb.SendConn) }()

	if err := sb.SendStarted(); err != nil {
		return fail("%v", err)
	}
	return runProgram(sb, prog, stdinIsTerminal)
}

// parseArgs parses `__init -- <binary> [args...]`.
func parseArgs(args []string) (prog []string, ok bool) {
	if len(args) < 2 || args[1] != "__init" {
		return nil, false
	}
	rest := args[2:]
	if len(rest) < 2 || rest[0] != "--" {
		return nil, false
	}
	return rest[1:], true
}

// cloexecAbove marks each descriptor above n as close-on-exec.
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
		unix.CloseOnExec(fd) // the descriptor of the directory can already be gone
	}
	return nil
}

// takeTerminal makes fd the controlling terminal of the own session of init.
// With --new-session of bubblewrap, init is not the session leader (bubblewrap
// calls setsid and then forks), and TIOCSCTTY needs a session leader. So init
// first starts a session of its own. This session has no controlling terminal
// until TIOCSCTTY gives it fd, so the terminal of the host does not enter. A
// failure of either step is a setup failure.
func takeTerminal(fd int) error {
	if err := becomeLeader(); err != nil {
		return err
	}
	return unix.IoctlSetInt(fd, unix.TIOCSCTTY, 0)
}

// becomeLeader makes the process a session leader. It does nothing if the
// process is already a leader (setsid then fails with EPERM, because the
// process leads its group).
func becomeLeader() error {
	if sid, err := unix.Getsid(0); err == nil && sid == os.Getpid() {
		return nil
	}
	_, err := unix.Setsid()
	return err
}

func runProgram(sb *control.Sandbox, prog []string, stdinIsTerminal bool) int {
	path, err := exec.LookPath(prog[0])
	if err != nil {
		return lookupFailure(prog[0], err)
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
	if stdinIsTerminal {
		cmd.SysProcAttr.Foreground = true
		cmd.SysProcAttr.Ctty = 0
	}
	if err := cmd.Start(); err != nil {
		// The lookup found the file. A missing interpreter also gives ENOENT here.
		launchError(os.Stderr, prog[0], err)
		return 126
	}
	pgid := cmd.Process.Pid
	go func() {
		for {
			msg, err := sb.Recv()
			if err != nil {
				// The control channel is gone: kill the program. An error means
				// that the group already exited.
				_ = unix.Kill(-pgid, unix.SIGKILL)
				return
			}
			if msg.Inbound != nil {
				go ServeInbound(*msg.Inbound)
				continue
			}
			// An error means that the group already exited.
			_ = unix.Kill(-pgid, msg.Signal)
		}
	}()

	return waitProgram(sb, pgid, stdinIsTerminal)
}

// waitProgram waits until the program ends and returns its exit code. If stdin
// is a terminal, it also sees each stop of the program and reports it to the
// host. The wait does not use os/exec, because that wait cannot see a stop.
func waitProgram(sb *control.Sandbox, pid int, reportStops bool) int {
	options := 0
	if reportStops {
		options = unix.WUNTRACED
	}
	for {
		var ws unix.WaitStatus
		_, err := unix.Wait4(pid, &ws, options, nil)
		switch {
		case err == unix.EINTR:
		case err != nil:
			return 125
		case ws.Stopped():
			// If the host cannot get the report, the control channel is gone,
			// and the goroutine of Recv kills the program.
			_ = sb.SendStopped()
		default:
			return statusCode(ws)
		}
	}
}

// statusCode is the exit code of a finished program: 128+N if signal N ended
// it, otherwise its own exit code.
func statusCode(ws unix.WaitStatus) int {
	if ws.Signaled() {
		return 128 + int(ws.Signal())
	}
	return ws.ExitStatus()
}

// launchError writes a one-line message about a program that cannot start.
// The name and the system error can hold a newline or a control character,
// and the error can repeat the path, so both are escaped.
func launchError(w io.Writer, name string, err error) {
	fmt.Fprintf(w, "masen: %s: %s\n", escape.String(name), escape.String(err.Error()))
}

// lookupFailure reports a failed lookup. A missing name or path gives 127. Any
// other error, such as a missing execute permission or a directory, gives 126.
func lookupFailure(name string, err error) int {
	launchError(os.Stderr, name, err)
	switch {
	case errors.Is(err, exec.ErrNotFound), errors.Is(err, fs.ErrNotExist):
		return 127
	default:
		return 126
	}
}
