package hostrun

import (
	"errors"
	"io"
	"net"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"testing"

	"github.com/r4d01/masen/internal/control"
	"github.com/r4d01/masen/internal/proxy"
	"github.com/r4d01/masen/internal/term"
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

// A failure of the control listener after the start of the terminal relay
// must stop the relay. Afterward, nothing can read the input of the host.
func TestRunWithListenFailureStopsRelay(t *testing.T) {
	master, slave, err := term.OpenPTY()
	if err != nil {
		t.Skip(err)
	}
	defer master.Close()
	defer slave.Close()

	env, errf := testEnv(t)
	env.stdin = slave
	env.listen = func(f *os.File) (*control.Listener, error) {
		f.Close()
		return nil, errors.New("listen failed")
	}
	// The first run starts the own signal goroutine of the runtime, and this
	// goroutine stays. Count around the second run.
	runWith(runConfig{}, env)
	before := runtime.NumGoroutine()
	if c := runWith(runConfig{}, env); c != 125 {
		t.Fatalf("run = %d", c)
	}
	if !strings.Contains(readAll(t, errf), "listen failed") {
		t.Errorf("stderr lacks the listener error")
	}
	// relay.Stop joins the goroutines of the relay (input and output copiers,
	// window-size loop) before runWith returns, so the count is final here.
	// Without the stop, they would still run.
	if after := runtime.NumGoroutine(); after > before {
		t.Errorf("relay goroutines left running: %d before, %d after", before, after)
	}
}
