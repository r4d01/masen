package hostrun

import (
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

// wait runs cmd.Wait in a goroutine and closes the returned channel when it
// returns. The status is then in cmd.ProcessState.
func wait(cmd *exec.Cmd) <-chan struct{} {
	waited := make(chan struct{})
	go func() {
		defer close(waited)
		_ = cmd.Wait() // the status comes from ProcessState
	}()
	return waited
}

// statusCode is the exit code for a finished process: 128+N if it was killed
// by signal N, else its exit status. It is 1 for a nil or unknown state.
func statusCode(state *os.ProcessState) int {
	if state == nil {
		return 1
	}
	if ws, ok := state.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal())
	}
	if code := state.ExitCode(); code >= 0 {
		return code
	}
	return 1
}

// signalName is the name of a signal such as "SIGTERM", or sig.String() when
// the signal has no known name.
func signalName(sig os.Signal) string {
	if s, ok := sig.(syscall.Signal); ok {
		if name := unix.SignalName(s); name != "" {
			return name
		}
	}
	return sig.String()
}
