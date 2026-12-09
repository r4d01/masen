package hostrun

import (
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"testing"

	"github.com/r4d01/masen/internal/proxy"
)

func TestToSummary(t *testing.T) {
	list := []proxy.Refusal{
		{Method: "GET", Host: "a.example", Port: 80, Reason: "not allowed", Count: 3},
		{Method: "CONNECT", Host: "b.example", Port: 443, Reason: "port", Count: 1},
	}
	got, others := toSummary(list, 7, 0)
	if others != 7 {
		t.Errorf("others = %d", others)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d: %+v", len(got), got)
	}
	for i, r := range list {
		g := got[i]
		if g.Method != r.Method || g.Host != r.Host || g.Port != r.Port || g.Reason != r.Reason || g.Count != r.Count {
			t.Errorf("entry %d = %+v, want %+v", i, g, r)
		}
	}
}

func TestToSummaryRefusedConns(t *testing.T) {
	got, others := toSummary(nil, 2, 5)
	if others != 2 {
		t.Errorf("others = %d, the listener count must not change it", others)
	}
	if len(got) != 1 || got[0].Count != 5 || got[0].Method != "-" || !strings.Contains(got[0].Reason, "refused") {
		t.Errorf("got %+v", got)
	}
	if got, _ := toSummary(nil, 0, 0); len(got) != 0 {
		t.Errorf("zero adds nothing: %+v", got)
	}
}

func proxyList(n int) []proxy.Refusal {
	l := make([]proxy.Refusal, n)
	for i := range l {
		l[i] = proxy.Refusal{Method: "GET", Host: fmt.Sprintf("h%d.example", i), Port: 80, Reason: "not allowed", Count: 2}
	}
	return l
}

func TestToSummaryCapWithControl(t *testing.T) {
	got, others := toSummary(proxyList(100), 3, 5)
	if len(got) != 100 {
		t.Fatalf("len = %d, want 100", len(got))
	}
	last := got[99]
	if last.Method != "-" || last.Host != "control channel" || last.Count != 5 {
		t.Errorf("last = %+v", last)
	}
	if others != 3+2 {
		t.Errorf("others = %d, want 5 (dropped entry's count added)", others)
	}
	if got[98].Host != "h98.example" {
		t.Errorf("entry 98 = %+v", got[98])
	}
}

func TestToSummaryBelowCap(t *testing.T) {
	got, others := toSummary(proxyList(99), 1, 5)
	if len(got) != 100 || others != 1 || got[99].Count != 5 || got[98].Host != "h98.example" {
		t.Errorf("len %d others %d last %+v", len(got), others, got[len(got)-1])
	}
}

func TestToSummaryCapWithoutControl(t *testing.T) {
	got, others := toSummary(proxyList(100), 0, 0)
	if len(got) != 100 || others != 0 {
		t.Errorf("len %d others %d", len(got), others)
	}
}

func finished(t *testing.T, script string) *os.ProcessState {
	t.Helper()
	cmd := exec.Command("sh", "-c", script)
	_ = cmd.Run()
	return cmd.ProcessState
}

func TestExitCode(t *testing.T) {
	if c := exitCode(finished(t, "exit 42"), true); c != 42 {
		t.Errorf("exit 42 = %d", c)
	}
	if c := exitCode(finished(t, "exit 0"), true); c != 0 {
		t.Errorf("exit 0 = %d", c)
	}
	if c := exitCode(finished(t, "kill -9 $$"), true); c != 137 {
		t.Errorf("killed by 9 = %d", c)
	}
	if c := exitCode(finished(t, "exit 3"), false); c != 125 {
		t.Errorf("not started = %d", c)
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
