package hostrun

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
)

func finished(t *testing.T, script string) *os.ProcessState {
	t.Helper()
	cmd := exec.Command("sh", "-c", script)
	_ = cmd.Run()
	return cmd.ProcessState
}

func TestStatusCode(t *testing.T) {
	for _, c := range []struct {
		name   string
		state  *os.ProcessState
		expect int
	}{
		{"exit 0", finished(t, "exit 0"), 0},
		{"exit 42", finished(t, "exit 42"), 42},
		{"killed by 9", finished(t, "kill -9 $$"), 137},
		{"nil state", nil, 1},
	} {
		if got := statusCode(c.state); got != c.expect {
			t.Errorf("%s = %d, want %d", c.name, got, c.expect)
		}
	}
}

type otherSignal struct{}

func (otherSignal) String() string { return "other" }
func (otherSignal) Signal()        {}

func TestSignalName(t *testing.T) {
	for sig, want := range map[os.Signal]string{
		syscall.SIGINT:  "SIGINT",
		syscall.SIGQUIT: "SIGQUIT",
		syscall.SIGTERM: "SIGTERM",
		syscall.SIGHUP:  "SIGHUP",
		otherSignal{}:   "other",
	} {
		if got := signalName(sig); got != want {
			t.Errorf("signalName(%v) = %q, want %q", sig, got, want)
		}
	}
}
