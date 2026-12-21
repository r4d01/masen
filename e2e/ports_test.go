//go:build e2e

package e2e

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// portEchoDir builds e2e/testdata/portecho with CGO_ENABLED=0 in a
// temporary directory. It returns the directory, which the test mounts read-only.
func portEchoDir(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	build := exec.Command("go", "build", "-trimpath", "-o", filepath.Join(bin, "portecho"), "./testdata/portecho")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building portecho: %v\n%s", err, out)
	}
	return bin
}

// freePort returns a port number that was free on addr (a host address) a
// moment ago.
func freePort(t *testing.T, network, addr string) int {
	t.Helper()
	l, err := net.Listen(network, addr)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// portRun is a masen run that continues.
type portRun struct {
	cmd    *exec.Cmd
	stderr *bytes.Buffer
}

// startPortRun starts masen. It returns after the program prints
// "listening". The caller ends the run with stop.
func startPortRun(t *testing.T, e *testEnv, args ...string) *portRun {
	t.Helper()
	cmd := exec.Command(masenBin, args...)
	cmd.Dir = e.WorkDir
	cmd.Env = []string{"HOME=" + e.Home, "PATH=" + os.Getenv("PATH"), "NO_COLOR=1"}
	var se bytes.Buffer
	cmd.Stderr = &se
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	r := &portRun{cmd: cmd, stderr: &se}
	t.Cleanup(func() { cmd.Process.Kill() })

	ready := make(chan error, 1)
	go func() {
		line, err := bufio.NewReader(out).ReadString('\n')
		if err == nil && strings.TrimSpace(line) != "listening" {
			err = fmt.Errorf("first output line %q, want listening", line)
		}
		ready <- err
	}()
	select {
	case err := <-ready:
		if err != nil {
			cmd.Process.Kill()
			cmd.Wait()
			t.Fatalf("waiting for the program: %v\nstderr: %s", err, se.String())
		}
	case <-time.After(runTimeout):
		cmd.Process.Kill()
		cmd.Wait()
		t.Fatalf("the program did not print listening\nstderr: %s", se.String())
	}
	return r
}

// stop sends SIGTERM to masen and waits for it. It returns the exit code and
// the text that masen wrote to stderr.
func (r *portRun) stop(t *testing.T) (int, string) {
	t.Helper()
	r.cmd.Process.Signal(syscall.SIGTERM)
	err := r.cmd.Wait()
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			t.Fatalf("waiting for masen: %v", err)
		}
		code = ee.ExitCode()
	}
	return code, r.stderr.String() // Wait ended the stderr copier
}

// echoOnce sends a line to addr and expects the same line back.
func echoOnce(t *testing.T, network, addr string) {
	t.Helper()
	c, err := net.DialTimeout(network, addr, 10*time.Second)
	if err != nil {
		t.Fatalf("dial %s: %v", addr, err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.WriteString(c, "hello\n"); err != nil {
		t.Fatal(err)
	}
	got, err := bufio.NewReader(c).ReadString('\n')
	if err != nil || got != "hello\n" {
		t.Fatalf("echo from %s: %q, %v", addr, got, err)
	}
}

// needIPv6Loopback skips the test when the host has no ::1.
func needIPv6Loopback(t *testing.T) {
	t.Helper()
	l, err := net.Listen("tcp", "[::1]:0")
	if err != nil {
		t.Skipf("no IPv6 loopback on this host: %v", err)
	}
	l.Close()
}

func TestPortFlagAddresses(t *testing.T) {
	bin := portEchoDir(t)
	tests := []struct {
		name     string
		skipV6   bool
		sandbox  string // address on which the program listens in the sandbox
		flagAddr string // host address in --port ("" for the default)
		dial     func(host int) (network, addr string)
	}{
		{name: "127.0.0.1", sandbox: "127.0.0.1:%d", dial: func(h int) (string, string) { return "tcp", fmt.Sprintf("127.0.0.1:%d", h) }},
		{name: "ipv6 only", skipV6: true, sandbox: "[::1]:%d", flagAddr: "[::1]:", dial: func(h int) (string, string) { return "tcp6", fmt.Sprintf("[::1]:%d", h) }},
		{name: "0.0.0.0", sandbox: "0.0.0.0:%d", flagAddr: "0.0.0.0:", dial: func(h int) (string, string) { return "tcp", fmt.Sprintf("127.0.0.1:%d", h) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.skipV6 {
				needIPv6Loopback(t)
			}
			e := newEnv(t)
			host := freePort(t, "tcp", "127.0.0.1:0")
			sb := freePort(t, "tcp", "127.0.0.1:0")
			if sb == 3128 {
				sb = 40123
			}
			r := startPortRun(t, e, "--mount", bin+":ro",
				"--port", fmt.Sprintf("%s%d:%d", tc.flagAddr, host, sb),
				filepath.Join(bin, "portecho"), fmt.Sprintf(tc.sandbox, sb))
			network, addr := tc.dial(host)
			echoOnce(t, network, addr)
			_, stderr := r.stop(t)
			if !strings.Contains(stderr, "command line") {
				t.Errorf("summary does not show the port as from the command line:\n%s", stderr)
			}
		})
	}
}

func TestPortProjectSummary(t *testing.T) {
	bin := portEchoDir(t)
	e := newEnv(t)
	loop := freePort(t, "tcp", "127.0.0.1:0")
	open := freePort(t, "tcp", "127.0.0.1:0")
	for open == loop {
		open = freePort(t, "tcp", "127.0.0.1:0")
	}
	sb := 40124
	e.writeProject(t, fmt.Sprintf("ports:\n  - \"%d:%d\"\n  - \"0.0.0.0:%d:%d\"\n", loop, sb, open, sb))
	r := startPortRun(t, e, "--mount", bin+":ro", filepath.Join(bin, "portecho"), "127.0.0.1:"+strconv.Itoa(sb))
	echoOnce(t, "tcp", fmt.Sprintf("127.0.0.1:%d", loop))
	echoOnce(t, "tcp", fmt.Sprintf("127.0.0.1:%d", open))
	_, stderr := r.stop(t)
	var lines []string
	for _, l := range strings.Split(stderr, "\n") {
		if strings.Contains(l, "-> sandbox") {
			lines = append(lines, strings.TrimSpace(l))
		}
	}
	want := []string{
		fmt.Sprintf("127.0.0.1:%d -> sandbox %d  project file", loop, sb),
		fmt.Sprintf("0.0.0.0:%d -> sandbox %d  project file  open to the network", open, sb),
	}
	if len(lines) != 2 {
		t.Fatalf("Ports lines %q, want %d lines\nstderr: %s", lines, len(want), stderr)
	}
	for i, w := range want {
		if strings.Join(strings.Fields(lines[i]), " ") != strings.Join(strings.Fields(w), " ") {
			t.Errorf("Ports line %d is %q, want %q", i, lines[i], w)
		}
	}
}

func TestPortHostPortFreedAfterExit(t *testing.T) {
	bin := portEchoDir(t)
	e := newEnv(t)
	host := freePort(t, "tcp", "127.0.0.1:0")
	r := startPortRun(t, e, "--mount", bin+":ro", "--port", fmt.Sprintf("%d:40125", host),
		filepath.Join(bin, "portecho"), "127.0.0.1:40125")
	echoOnce(t, "tcp", fmt.Sprintf("127.0.0.1:%d", host))
	r.stop(t)
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", host))
	if err != nil {
		t.Fatalf("the host port is still taken after masen exited: %v", err)
	}
	l.Close()
}

func TestPortRefusals(t *testing.T) {
	held, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	heldPort := held.Addr().(*net.TCPAddr).Port

	tests := []struct {
		name    string
		project string
		args    []string
		want    string
	}{
		{name: "host port in use", args: []string{"--port", fmt.Sprintf("%d:3000", heldPort)}, want: "address already in use"},
		{name: "below 1024", args: []string{"--port", "80"}, want: "cannot listen below 1024"},
		{name: "relay port", args: []string{"--port", "3128"}, want: "sandbox port 3128 is taken by masen's relay"},
		{name: "host name", args: []string{"--port", "localhost:8080:3000"}, want: `"localhost" is not an IP address`},
		{name: "empty address", args: []string{"--port", "::3000"}, want: "write PORT, HOSTPORT:PORT or ADDRESS:HOSTPORT:PORT"},
		{name: "unmatched bracket", args: []string{"--port", "127.0.0.1]:8080:3000"}, want: "write PORT, HOSTPORT:PORT or ADDRESS:HOSTPORT:PORT"},
		{name: "double bracket", args: []string{"--port", "[[::1]:8080:3000"}, want: "write PORT, HOSTPORT:PORT or ADDRESS:HOSTPORT:PORT"},
		{name: "address without host port", args: []string{"--port", "127.0.0.1:3000"}, want: "write PORT, HOSTPORT:PORT or ADDRESS:HOSTPORT:PORT"},
		{name: "project file and command line", project: "ports:\n  - \"3000\"\n", args: []string{"--port", "0.0.0.0:3000:3000"}, want: "both use host port 3000"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			if tc.project != "" {
				e.writeProject(t, tc.project)
			}
			r := run(t, e, append(tc.args, "true")...)
			if r.Code != 125 {
				t.Errorf("exit code %d, want 125\nstderr: %s", r.Code, r.Stderr)
			}
			if r.Stdout != "" {
				t.Errorf("stdout %q, want nothing", r.Stdout)
			}
			if !strings.HasPrefix(r.Stderr, "masen: port ") || strings.Count(r.Stderr, "\n") != 1 {
				t.Errorf("stderr is not a single masen: port error:\n%s", r.Stderr)
			}
			if !strings.Contains(r.Stderr, tc.want) {
				t.Errorf("stderr lacks %q:\n%s", tc.want, r.Stderr)
			}
		})
	}
}

func TestPortProgramDoesNotListen(t *testing.T) {
	e := newEnv(t)
	host := freePort(t, "tcp", "127.0.0.1:0")
	r := startPortRun(t, e, "--port", fmt.Sprintf("%d:3000", host), "sh", "-c", "echo listening; exec sleep 60")
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", host), 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	c.SetDeadline(time.Now().Add(10 * time.Second))
	n, err := c.Read(make([]byte, 1))
	c.Close()
	if n != 0 || err == nil {
		t.Errorf("read %d bytes, %v; want the connection closed", n, err)
	} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Errorf("the connection was not closed: %v", err)
	}
	code, stderr := r.stop(t)
	if code != 128+int(syscall.SIGTERM) {
		t.Errorf("exit code %d, want the program's 143 (killed by SIGTERM)\nstderr: %s", code, stderr)
	}
}
