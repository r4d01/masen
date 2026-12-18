package hostrun

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/r4d01/masen/internal/control"
	"github.com/r4d01/masen/internal/proxy"
)

func TestToSummary(t *testing.T) {
	list := []proxy.Refusal{
		{Method: "GET", Host: "a.example", Port: 80, Reason: "not allowed", Count: 3},
		{Method: "CONNECT", Host: "b.example", Port: 443, Reason: "port", Count: 1},
	}
	got := toSummary(list, 7, 5, 2)
	if got.Others != 7 || got.Control != 5 || got.Dropped != 2 {
		t.Errorf("others = %d, control = %d", got.Others, got.Control)
	}
	if len(got.List) != 2 {
		t.Fatalf("len = %d: %+v", len(got.List), got.List)
	}
	for i, r := range list {
		g := got.List[i]
		if g.Method != r.Method || g.Host != r.Host || g.Port != r.Port || g.Reason != r.Reason || g.Count != r.Count {
			t.Errorf("entry %d = %+v, want %+v", i, g, r)
		}
	}
}

func TestToSummaryEmpty(t *testing.T) {
	got := toSummary(nil, 0, 0, 0)
	if len(got.List) != 0 || got.Others != 0 || got.Control != 0 {
		t.Errorf("got %+v", got)
	}
}

func testEnv(t *testing.T) (runEnv, *os.File) {
	t.Helper()
	in, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	out, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	errf, err := os.CreateTemp(t.TempDir(), "err")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Close(); out.Close(); errf.Close() })
	return runEnv{
		stdin: in, stdout: out, stderr: errf,
		resolver:   net.DefaultResolver,
		notify:     func(chan<- os.Signal, ...os.Signal) {},
		stopNotify: signal.Stop,
		listen:     control.NewListener,
	}, errf
}

func readAll(t *testing.T, f *os.File) string {
	t.Helper()
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	return string(b)
}

func TestRunWithMissingBwrap(t *testing.T) {
	for _, bw := range []string{"", "/nonexistent/bwrap"} {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		env, errf := testEnv(t)
		if c := runWith(runConfig{Bwrap: bw, Files: []*os.File{r}}, env); c != 125 {
			t.Errorf("bwrap %q: run = %d", bw, c)
		}
		if _, err := r.Stat(); err == nil {
			t.Errorf("bwrap %q: descriptor not closed", bw)
		}
		w.Close()
		if !strings.HasPrefix(readAll(t, errf), "masen: ") {
			t.Errorf("bwrap %q: no masen error line", bw)
		}
	}
}

// A control-listener failure after the terminal relay started must stop the
// relay: afterwards nothing may read the host's input any more.
func TestRunWithListenFailureStopsRelay(t *testing.T) {
	mfd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Skip("no /dev/ptmx:", err)
	}
	master := os.NewFile(uintptr(mfd), "ptmx")
	defer master.Close()
	n, err := unix.IoctlGetInt(mfd, unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.IoctlSetPointerInt(mfd, unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer slave.Close()

	env, errf := testEnv(t)
	env.stdin = slave
	env.listen = func(f *os.File) (*control.Listener, error) {
		f.Close()
		return nil, errors.New("listen failed")
	}
	if c := runWith(runConfig{}, env); c != 125 {
		t.Fatalf("run = %d", c)
	}
	if !strings.Contains(readAll(t, errf), "listen failed") {
		t.Errorf("stderr lacks the listener error")
	}

	if _, err := master.WriteString("x\n"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if err := unix.SetNonblock(int(slave.Fd()), true); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 2)
	if got, err := unix.Read(int(slave.Fd()), buf); err != nil || got != 2 {
		t.Errorf("input was consumed after run returned: read %d, %v", got, err)
	}
}
