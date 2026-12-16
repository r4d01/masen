//go:build integration

package hostrun

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/r4d01/masen/internal/control"
	"github.com/r4d01/masen/internal/ide"
	"github.com/r4d01/masen/internal/profile"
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
		msg, err := sb.Recv()
		if err != nil || msg.Signal == 0 {
			return 98
		}
		return 128 + int(msg.Signal)
	case mode == "ide":
		c, err := sb.SendIDE()
		if err != nil {
			return 97
		}
		fmt.Fprint(c, "ping\n")
		line, _ := bufio.NewReader(c).ReadString('\n')
		fmt.Print("answer: ", line)
		return 0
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

func TestIDELinkInRun(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				line, _ := bufio.NewReader(c).ReadString('\n')
				fmt.Fprint(c, "echo "+line)
			}()
		}
	}()
	port := uint16(l.Addr().(*net.TCPAddr).Port)
	env, _ := testEnv(t)
	cfg := runConfig{Spec: spec.Spec{IDE: &spec.IDE{Port: port}}}
	if c := runFake(t, "ide", cfg, env); c != 0 {
		t.Fatalf("code = %d", c)
	}
	if out := readAll(t, env.stdout); out != "answer: echo ping\n" {
		t.Errorf("output %q", out)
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

// fakeMain runs main with the real run and this test binary as bwrap. The
// marker file records that run was reached.
func fakeMain(t *testing.T, args ...string) (code int, stderr string, started bool) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(base, "home")
	proj := filepath.Join(home, "proj")
	extra := filepath.Join(home, "extra")
	for _, d := range []string{filepath.Join(home, ".config", "masen"), proj, extra} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	marker := filepath.Join(base, "started")
	bw := filepath.Join(base, "bwrap")
	if err := os.WriteFile(bw, []byte("x"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeEnv, "exit:0")
	var out, errb bytes.Buffer
	d := deps{
		getenv:       func(k string) string { return map[string]string{"HOME": home}[k] },
		environ:      func() []string { return []string{"HOME=" + home, "PATH=/usr/bin"} },
		physicalCwd:  func() (string, error) { return proj, nil },
		executable:   func() (string, error) { return os.Args[0], nil },
		lookupBwrap:  func() (string, error) { return bw, nil },
		checkVersion: func(string, bool) error { return nil },
		stdout:       &out,
		stderr:       &errb,
		run: func(c runConfig) int {
			c.Bwrap = os.Args[0]
			os.WriteFile(marker, nil, 0o600)
			return run(c)
		},
	}
	args = append(args[:len(args):len(args)], "true")
	for i, a := range args {
		args[i] = strings.ReplaceAll(a, "EXTRA", extra)
	}
	code = main(append([]string{"masen"}, args...), d)
	_, err = os.Stat(marker)
	return code, errb.String(), err == nil
}

func TestNoProfileRunsWithDefaults(t *testing.T) {
	code, stderr, started := fakeMain(t, "--mount", "EXTRA:ro")
	if code != 0 || !started {
		t.Fatalf("exit = %d, started = %v; stderr:\n%s", code, started, stderr)
	}
	for _, want := range []string{"Profile: none for this folder, using the defaults; masen --import <file or URL> creates ", "extra"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, stderr)
		}
	}
}

func TestPortInUseNeverStartsBwrap(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	host := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	code, stderr, started := fakeMain(t, "--port", host+":3000")
	if code != 125 || started {
		t.Fatalf("exit = %d, started = %v; stderr:\n%s", code, started, stderr)
	}
	if !strings.Contains(stderr, "address already in use") || strings.Contains(stderr, "Profile:") {
		t.Errorf("stderr:\n%s", stderr)
	}
}

func TestPortShownAndFreedAfterRun(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	host := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	l.Close()
	code, stderr, started := fakeMain(t, "--port", host+":3000")
	if code != 0 || !started {
		t.Fatalf("exit = %d, started = %v; stderr:\n%s", code, started, stderr)
	}
	if !strings.Contains(stderr, "Ports:") || !strings.Contains(stderr, host) {
		t.Errorf("no Ports section:\n%s", stderr)
	}
	again, err := net.Listen("tcp4", "127.0.0.1:"+host)
	if err != nil {
		t.Fatalf("port not freed: %v", err)
	}
	again.Close()
}

func TestIDERealFindAndFakeBwrap(t *testing.T) {
	for _, tc := range []struct {
		name   string
		lock   func(proj string) string // the lock file's content; "" writes none
		wantIn []string
		wantNo []string
	}{
		{"window", func(proj string) string {
			return fmt.Sprintf(`{"pid":%d,"workspaceFolders":[%q]}`, os.Getpid(), proj)
		}, []string{"IDE: VS Code on 127.0.0.1:12345 (", "/.claude/ide/12345.lock)", "claude: ide"}, nil},
		{"other folder", func(string) string {
			return fmt.Sprintf(`{"pid":%d,"workspaceFolders":["/elsewhere"]}`, os.Getpid())
		}, []string{"IDE: no VS Code window for "}, []string{"claude: ide"}},
		{"no lock", func(string) string { return "" }, []string{"IDE: no VS Code window for "}, []string{"claude: ide"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var argv []string
			code, stderr, started := fakeMainIDE(t, func(home, proj string) {
				if body := tc.lock(proj); body != "" {
					if err := os.WriteFile(filepath.Join(home, ".claude", "ide", "12345.lock"), []byte(body), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}, &argv)
			if code != 0 || !started {
				t.Fatalf("exit = %d, started = %v; stderr:\n%s", code, started, stderr)
			}
			for _, w := range tc.wantIn {
				if !strings.Contains(stderr, w) {
					t.Errorf("stderr lacks %q:\n%s", w, stderr)
				}
			}
			for _, w := range tc.wantNo {
				if strings.Contains(stderr, w) {
					t.Errorf("stderr has %q:\n%s", w, stderr)
				}
			}
			joined := strings.Join(argv, " ")
			has := strings.Contains(joined, "--ide-port 12345") && strings.Contains(joined, "--ro-bind")
			if has != (tc.name == "window") {
				t.Errorf("argv has the link = %v: %s", has, joined)
			}
		})
	}
}

// fakeMainIDE runs main with a profile that turns claude: ide on, the real
// ide.Find and the real run with this test binary as bwrap.
func fakeMainIDE(t *testing.T, setup func(home, proj string), argv *[]string, args ...string) (code int, stderr string, started bool) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(base, "home")
	proj := filepath.Join(home, "proj")
	for _, d := range []string{filepath.Join(home, ".config", "masen"), filepath.Join(home, ".claude", "ide"), proj} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	prof := filepath.Join(home, ".config", "masen", profile.FileName(proj))
	if err := os.WriteFile(prof, []byte("claude:\n  ide: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	setup(home, proj)
	bw := filepath.Join(base, "bwrap")
	if err := os.WriteFile(bw, []byte("x"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeEnv, "exit:0")
	var out, errb bytes.Buffer
	marker := false
	d := deps{
		getenv:       func(k string) string { return map[string]string{"HOME": home}[k] },
		environ:      func() []string { return []string{"HOME=" + home, "PATH=/usr/bin"} },
		physicalCwd:  func() (string, error) { return proj, nil },
		executable:   func() (string, error) { return os.Args[0], nil },
		lookupBwrap:  func() (string, error) { return bw, nil },
		findIDE:      ide.Find,
		checkVersion: func(string, bool) error { return nil },
		stdout:       &out,
		stderr:       &errb,
		run: func(c runConfig) int {
			*argv = c.Argv
			marker = true
			c.Bwrap = os.Args[0]
			return run(c)
		},
	}
	code = main(append(append([]string{"masen"}, args...), "true"), d)
	return code, errb.String(), marker
}

func TestIDEPortClashWithFakeBwrap(t *testing.T) {
	var argv []string
	code, stderr, started := fakeMainIDE(t, func(home, proj string) {
		body := fmt.Sprintf(`{"pid":%d,"workspaceFolders":[%q]}`, os.Getpid(), proj)
		if err := os.WriteFile(filepath.Join(home, ".claude", "ide", "12345.lock"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}, &argv, "--port", "20000:12345")
	if code != 125 || started {
		t.Fatalf("exit = %d, started = %v; stderr:\n%s", code, started, stderr)
	}
	if !strings.Contains(stderr, "sandbox port 12345 is the VS Code window's port") || strings.Contains(stderr, "Profile:") {
		t.Errorf("stderr:\n%s", stderr)
	}
}
