//go:build integration

package hostrun

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/r4d01/masen/internal/control"
	"github.com/r4d01/masen/internal/spec"
)

const fakeEnv = "MASEN_FAKE_BWRAP"

// TestMain lets the test binary act as bubblewrap: run re-executes it as
// cfg.Bwrap, with the mode in MASEN_FAKE_BWRAP.
func TestMain(m *testing.M) {
	if mode := os.Getenv(fakeEnv); mode != "" {
		os.Exit(fakeBwrap(mode))
	}
	os.Exit(m.Run())
}

func fakeBwrap(mode string) int {
	if mode == "nosetup" {
		fmt.Fprintln(os.Stderr, "fake bwrap: setup error")
		return 1
	}
	sb, err := control.NewSandboxFD(3)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake bwrap:", err)
		return 99
	}
	defer sb.Close()
	if err := sb.SendStarted(); err != nil {
		return 99
	}
	switch {
	case strings.HasPrefix(mode, "exit:"):
		n, _ := strconv.Atoi(strings.TrimPrefix(mode, "exit:"))
		return n
	case strings.HasPrefix(mode, "fds:"):
		n, _ := strconv.Atoi(strings.TrimPrefix(mode, "fds:"))
		for fd := 4; fd < 4+n; fd++ {
			b, _ := io.ReadAll(os.NewFile(uintptr(fd), "data"))
			fmt.Printf("fd%d=%s\n", fd, b)
		}
		return 0
	case mode == "signal":
		sig, err := sb.RecvSignal()
		if err != nil {
			return 98
		}
		return 128 + int(sig)
	case mode == "refuse":
		c, err := sb.SendConn()
		if err != nil {
			return 97
		}
		fmt.Fprint(c, "GET http://denied.example/ HTTP/1.1\r\nHost: denied.example\r\n\r\n")
		line, _ := bufio.NewReader(c).ReadString('\n')
		fmt.Print("answer: ", line)
		return 0
	}
	return 96
}

func runFake(t *testing.T, mode string, cfg runConfig, env runEnv) int {
	t.Helper()
	t.Setenv(fakeEnv, mode)
	cfg.Bwrap = os.Args[0]
	return runWith(cfg, env)
}

func TestSetupFailure(t *testing.T) {
	env, errf := testEnv(t)
	if c := runFake(t, "nosetup", runConfig{}, env); c != 125 {
		t.Errorf("code = %d", c)
	}
	msg := readAll(t, errf)
	if !strings.Contains(msg, "fake bwrap: setup error") {
		t.Errorf("bwrap's error output not shown: %q", msg)
	}
	if !strings.Contains(msg, "the sandbox setup failed") {
		t.Errorf("no setup failure line: %q", msg)
	}
}

func TestExitCodesAfterStarted(t *testing.T) {
	for _, n := range []int{0, 1, 42} {
		env, errf := testEnv(t)
		if c := runFake(t, fmt.Sprintf("exit:%d", n), runConfig{}, env); c != n {
			t.Errorf("exit:%d gave %d", n, c)
		}
		if msg := readAll(t, errf); strings.Contains(msg, "masen:") {
			t.Errorf("exit:%d: unexpected masen output %q", n, msg)
		}
	}
}

func TestDataDescriptorOrder(t *testing.T) {
	var files []*os.File
	for _, content := range []string{"alpha", "beta", "gamma"} {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprint(w, content)
		w.Close()
		files = append(files, r)
	}
	env, _ := testEnv(t)
	if c := runFake(t, "fds:3", runConfig{Files: files}, env); c != 0 {
		t.Fatalf("code = %d", c)
	}
	out := readAll(t, env.stdout)
	want := "fd4=alpha\nfd5=beta\nfd6=gamma\n"
	if out != want {
		t.Errorf("output %q, want %q", out, want)
	}
	for _, f := range files {
		if _, err := f.Stat(); err == nil {
			t.Error("descriptor not closed in the parent")
		}
	}
}

func TestSignalForwarded(t *testing.T) {
	env, _ := testEnv(t)
	env.notify = func(c chan<- os.Signal, sigs ...os.Signal) {
		want := map[os.Signal]bool{syscall.SIGINT: true, syscall.SIGTERM: true, syscall.SIGHUP: true, syscall.SIGQUIT: true}
		for _, s := range sigs {
			delete(want, s)
		}
		if len(want) != 0 {
			t.Errorf("not subscribed to %v", want)
		}
		// The channel is buffered and the control socket queues the message,
		// so sending before bwrap starts is safe.
		c <- syscall.SIGTERM
	}
	done := make(chan int, 1)
	go func() { done <- runFake(t, "signal", runConfig{}, env) }()
	select {
	case c := <-done:
		if c != 128+int(syscall.SIGTERM) {
			t.Errorf("code = %d", c)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("run did not finish")
	}
}

func TestRefusalPrintedAfterRun(t *testing.T) {
	env, errf := testEnv(t)
	cfg := runConfig{Spec: spec.Spec{}}
	if c := runFake(t, "refuse", cfg, env); c != 0 {
		t.Fatalf("code = %d", c)
	}
	msg := readAll(t, errf)
	if !strings.Contains(msg, "Refused requests:") || !strings.Contains(msg, "denied.example") {
		t.Errorf("refusal not printed: %q", msg)
	}
	if out := readAll(t, env.stdout); !strings.Contains(out, "403") {
		t.Errorf("the sandbox did not get a 403: %q", out)
	}
}
