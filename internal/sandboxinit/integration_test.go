//go:build integration

package sandboxinit

import (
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

	"github.com/r4d01/masen/internal/control"
	"golang.org/x/sys/unix"
)

const markerEnv = "MASEN_TEST_INIT_ADDR"

func TestMain(m *testing.M) {
	if addr := os.Getenv(markerEnv); addr != "" {
		listenAddr = addr
		os.Exit(Main(os.Args))
	}
	os.Exit(m.Run())
}

type initProc struct {
	t      *testing.T
	cmd    *exec.Cmd
	l      *control.Listener
	addr   string
	done   chan int
	exited chan struct{}
}

func freeAddr(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// startInit runs the test binary as `__init -- prog...`.
func startInit(t *testing.T, addr string, prog ...string) *initProc {
	return startInitWith(t, addr, nil, prog...)
}

func startInitWith(t *testing.T, addr string, setup func(*exec.Cmd), prog ...string) *initProc {
	t.Helper()
	h, s, err := control.Pair()
	if err != nil {
		t.Fatal(err)
	}
	l, err := control.NewListener(h)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], append([]string{"__init", "--"}, prog...)...)
	cmd.Env = append(os.Environ(), markerEnv+"="+addr)
	cmd.Stderr = os.Stderr
	cmd.ExtraFiles = []*os.File{s}
	if setup != nil {
		setup(cmd)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	s.Close()
	p := &initProc{t: t, cmd: cmd, l: l, addr: addr, done: make(chan int, 1), exited: make(chan struct{})}
	go func() {
		cmd.Wait()
		p.done <- cmd.ProcessState.ExitCode()
		close(p.exited)
	}()
	t.Cleanup(func() {
		// A close of the channel makes init kill the group of the program, so
		// no orphan stays after the test. The kill is the fallback.
		l.Close()
		select {
		case <-p.exited:
		case <-time.After(5 * time.Second):
			cmd.Process.Kill()
		}
	})
	return p
}

func (p *initProc) wait() int {
	p.t.Helper()
	select {
	case c := <-p.done:
		return c
	case <-time.After(10 * time.Second):
		p.t.Fatal("timeout waiting for init to exit")
		return 0
	}
}

func (p *initProc) waitStarted() {
	p.t.Helper()
	select {
	case <-p.l.Started():
	case <-time.After(10 * time.Second):
		p.t.Fatal("timeout waiting for started")
	}
}

func waitFile(t *testing.T, path string) string {
	t.Helper()
	for i := 0; i < 200; i++ {
		if b, err := os.ReadFile(path); err == nil && len(b) > 0 {
			return string(b)
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", path)
	return ""
}

func TestStartedBeforeProgram(t *testing.T) {
	dir := t.TempDir()
	ran, gate := filepath.Join(dir, "ran"), filepath.Join(dir, "gate")
	p := startInit(t, freeAddr(t), "sh", "-c",
		`echo x > `+ran+`; while [ ! -e `+gate+` ]; do sleep 0.02; done`)
	// The program can finish only after the gate exists. The started message
	// must arrive in all cases.
	p.waitStarted()
	os.WriteFile(gate, nil, 0o600)
	if c := p.wait(); c != 0 {
		t.Fatalf("exit = %d, want 0", c)
	}
}

func TestStartedSentBeforeLookup(t *testing.T) {
	p := startInit(t, freeAddr(t), "/nonexistent/prog")
	if c := p.wait(); c != 127 {
		t.Fatalf("exit = %d, want 127", c)
	}
	// The host side closes Started() from its own goroutine, so this can be
	// later than the exit of the program. Wait for it. Do not sample it.
	select {
	case <-p.l.Started():
	case <-time.After(5 * time.Second):
		t.Fatal("started not sent before the lookup failed")
	}
}

func TestExitCodes(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain")
	os.WriteFile(plain, []byte("#!/bin/sh\n"), 0o644)
	noexec := filepath.Join(dir, "noexec")
	os.WriteFile(noexec, []byte("\x00\x01garbage"), 0o755)
	script := filepath.Join(dir, "script")
	os.WriteFile(script, []byte("#!/not-installed/my-python\n"), 0o755)
	tests := []struct {
		name string
		prog []string
		want int
	}{
		{"zero", []string{"true"}, 0},
		{"one", []string{"sh", "-c", "exit 1"}, 1},
		{"code", []string{"sh", "-c", "exit 42"}, 42},
		{"not found", []string{"no-such-program-masen"}, 127},
		{"not found path", []string{filepath.Join(dir, "missing")}, 127},
		{"missing interpreter", []string{script}, 126},
		{"not executable", []string{plain}, 126},
		{"bad format", []string{noexec}, 126},
		{"directory", []string{dir}, 126},
		{"signal 9", []string{"sh", "-c", "kill -9 $$"}, 137},
		{"signal 15", []string{"sh", "-c", "kill -15 $$"}, 143},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := startInit(t, freeAddr(t), tc.prog...)
			if c := p.wait(); c != tc.want {
				t.Fatalf("exit = %d, want %d", c, tc.want)
			}
		})
	}
}

func TestSetupFailureNoStarted(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	p := startInit(t, busy.Addr().String(), "true")
	if c := p.wait(); c != 125 {
		t.Fatalf("exit = %d, want 125", c)
	}
	select {
	case <-p.l.Started():
		t.Fatal("started sent after a setup failure")
	default:
	}
}

func TestSignalForwarded(t *testing.T) {
	ready := filepath.Join(t.TempDir(), "ready")
	p := startInit(t, freeAddr(t), "sh", "-c",
		`trap 'exit 42' TERM; echo r > `+ready+`; while :; do sleep 0.05; done`)
	waitFile(t, ready)
	if err := p.l.SendSignal(unix.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if c := p.wait(); c != 42 {
		t.Fatalf("exit = %d, want 42", c)
	}
}

func TestSignalReachesProcessGroup(t *testing.T) {
	pidf := filepath.Join(t.TempDir(), "pid")
	// The program is a shell whose child sleeps. SIGTERM must reach the child
	// too (same process group), not only the shell.
	p := startInit(t, freeAddr(t), "sh", "-c",
		`sleep 60 & echo $! > `+pidf+`; wait`)
	pid := atoi(t, strings.TrimSpace(waitFile(t, pidf)))
	p.l.SendSignal(unix.SIGTERM)
	p.wait()
	for i := 0; i < 100; i++ {
		if syscall.Kill(pid, 0) == syscall.ESRCH {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("grandchild survived SIGTERM to the group")
}

func atoi(t *testing.T, s string) int {
	t.Helper()
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			t.Fatalf("bad number %q", s)
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func TestKilledWhenChannelCloses(t *testing.T) {
	pidf := filepath.Join(t.TempDir(), "pid")
	p := startInit(t, freeAddr(t), "sh", "-c", `echo $$ > `+pidf+`; sleep 60 & wait`)
	pid := atoi(t, strings.TrimSpace(waitFile(t, pidf)))
	p.l.Close()
	if c := p.wait(); c != 137 {
		t.Fatalf("exit = %d, want 137", c)
	}
	for i := 0; i < 100; i++ {
		if syscall.Kill(pid, 0) == syscall.ESRCH {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("program survived the closed channel")
}

func TestDescriptorsNotInherited(t *testing.T) {
	extra, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer extra.Close()
	p := startInitWith(t, freeAddr(t), func(c *exec.Cmd) {
		c.ExtraFiles = append(c.ExtraFiles, extra, extra) // fds 4 and 5
	}, "sh", "-c",
		`for n in 3 4 5; do if test -e /proc/$$/fd/$n; then exit 7; fi; done; exit 0`)
	if c := p.wait(); c != 0 {
		t.Fatalf("exit = %d, want 0 (7 means a descriptor above 2 leaked)", c)
	}
}

func TestRelay(t *testing.T) {
	addr := freeAddr(t)
	p := startInit(t, addr, "sleep", "30")
	p.waitStarted()

	got := make(chan string, 1)
	go func() {
		c, err := p.l.Accept()
		if err != nil {
			got <- "accept: " + err.Error()
			return
		}
		defer c.Close()
		b, _ := io.ReadAll(c) // returns after the half-close of the client
		c.Write([]byte("re:" + string(b)))
		got <- string(b)
	}()

	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Write([]byte("hello"))
	c.(*net.TCPConn).CloseWrite()
	c.SetReadDeadline(time.Now().Add(10 * time.Second))
	reply, err := io.ReadAll(c)
	if err != nil {
		t.Fatal(err)
	}
	if string(reply) != "re:hello" {
		t.Fatalf("reply = %q", reply)
	}
	if s := <-got; s != "hello" {
		t.Fatalf("host saw %q", s)
	}
}

// openPTY returns a pseudo-terminal slave. The test drains the master until the
// test ends.
func openPTY(t *testing.T) *os.File {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skip("no /dev/ptmx:", err)
	}
	t.Cleanup(func() { master.Close() })
	if err := unix.IoctlSetPointerInt(int(master.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Skip(err)
	}
	n, err := unix.IoctlGetInt(int(master.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Skip(err)
	}
	slave, err := os.OpenFile("/dev/pts/"+itoa(n), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { slave.Close() })
	go io.Copy(io.Discard, master)
	return slave
}

// The program must see a terminal and be able to open it as /dev/tty. It must
// be its own process group and the foreground group.
const checkTerminal = `test -t 0 || exit 3; set -- $(cat /proc/$$/stat); test "$5" = "$8" || exit 4; test "$5" = "$$" || exit 5; : </dev/tty || exit 6`

const checkTerminalMsg = "exit = %d, want 0 (3 no terminal, 4 background, 5 not own group, 6 no /dev/tty)"

// init already leads a session whose controlling terminal is the slave.
func TestControllingTerminal(t *testing.T) {
	slave := openPTY(t)
	p := startInitWith(t, freeAddr(t), func(c *exec.Cmd) {
		c.Stdin, c.Stdout = slave, slave
		c.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	}, "sh", "-c", checkTerminal)
	if c := p.wait(); c != 0 {
		t.Fatalf(checkTerminalMsg, c)
	}
}

// wrapInSession runs init as bubblewrap does: in a session that another process
// leads and that has no controlling terminal. Init is then not the session
// leader.
func wrapInSession(c *exec.Cmd) {
	c.Args = append([]string{"sh", "-c", `exec 4<&0; "$0" "$@" <&4 4<&- & wait $!`, c.Path}, c.Args[1:]...)
	c.Path = "/bin/sh"
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

func TestControllingTerminalNotSessionLeader(t *testing.T) {
	slave := openPTY(t)
	p := startInitWith(t, freeAddr(t), func(c *exec.Cmd) {
		c.Stdin, c.Stdout, c.Stderr = slave, slave, slave
		wrapInSession(c)
	}, "sh", "-c", checkTerminal)
	if c := p.wait(); c != 0 {
		t.Fatalf(checkTerminalMsg, c)
	}
}

// Only stdout is a terminal. The program keeps the terminal on stdout, but it
// has no controlling terminal, also after it opens the terminal of stdout
// without O_NOCTTY. So /dev/tty fails. It has its own process group.
func TestControllingTerminalStdoutOnly(t *testing.T) {
	slave := openPTY(t)
	p := startInitWith(t, freeAddr(t), func(c *exec.Cmd) {
		c.Stdout = slave
		wrapInSession(c)
	}, "sh", "-c", `test -t 1 || exit 3
exec 5</proc/$$/fd/1
set -- $(cat /proc/$$/stat)
test "$5" = "$$" || exit 4
test "$7" = 0 || exit 5
if ( : </dev/tty ) 2>/dev/null; then exit 6; fi`)
	if c := p.wait(); c != 0 {
		t.Fatalf("exit = %d, want 0 (3 no terminal, 4 not own group, 5 has controlling terminal, 6 /dev/tty opens)", c)
	}
}

// With a pipe on stdin and a terminal on stdout, the program reads the pipe and
// /dev/tty fails before a deadline.
func TestPipedStdinNoDevTty(t *testing.T) {
	slave := openPTY(t)
	p := startInitWith(t, freeAddr(t), func(c *exec.Cmd) {
		c.Stdin = strings.NewReader("line\n")
		c.Stdout, c.Stderr = slave, slave
		wrapInSession(c)
	}, "sh", "-c", `read l || exit 3
test "$l" = line || exit 4
test -t 1 || exit 5
if ( : </dev/tty ) 2>/dev/null; then exit 6; fi`)
	done := make(chan int, 1)
	go func() { done <- p.wait() }()
	select {
	case c := <-done:
		if c != 0 {
			t.Fatalf("exit = %d, want 0 (3 no line, 4 wrong line, 5 stdout not terminal, 6 /dev/tty opens)", c)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the program did not end before the deadline")
	}
}

// A real setup failure must still fail: the terminal is already the controlling
// terminal of another session, so init cannot take it. Init exits with 125 and
// does not send started.
func TestControllingTerminalTaken(t *testing.T) {
	slave := openPTY(t)
	holder := exec.Command("sleep", "60")
	holder.Stdin = slave
	holder.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { holder.Process.Kill(); holder.Wait() })
	p := startInitWith(t, freeAddr(t), func(c *exec.Cmd) {
		c.Stdin, c.Stdout, c.Stderr = slave, slave, slave
		wrapInSession(c)
	}, "true")
	if c := p.wait(); c != 125 {
		t.Fatalf("exit = %d, want 125", c)
	}
	select {
	case <-p.l.Started():
		t.Fatal("started was sent")
	default:
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}

// inboundPair returns the host end of a stream socketpair and the
// control.Inbound for the sandbox end.
func inboundPair(t *testing.T, port int) (net.Conn, control.Inbound) {
	t.Helper()
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	hf := os.NewFile(uintptr(fds[0]), "host")
	host, err := net.FileConn(hf)
	hf.Close()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { host.Close() })
	return host, control.Inbound{Port: uint16(port), Conn: os.NewFile(uintptr(fds[1]), "sandbox")}
}

// echoOnce accepts one connection on l and replies with "echo:" and the data
// that it read.
func echoOnce(l net.Listener) {
	c, err := l.Accept()
	if err != nil {
		return
	}
	defer c.Close()
	b, _ := io.ReadAll(c)
	c.Write(append([]byte("echo:"), b...))
}

func testServeInbound(t *testing.T, network, addr string) {
	l, err := net.Listen(network, addr)
	if err != nil {
		t.Skipf("cannot listen on %s: %v", addr, err)
	}
	defer l.Close()
	go echoOnce(l)
	host, in := inboundPair(t, l.Addr().(*net.TCPAddr).Port)
	go ServeInbound(in)
	host.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := host.Write([]byte("hi")); err != nil {
		t.Fatal(err)
	}
	host.(*net.UnixConn).CloseWrite()
	got, err := io.ReadAll(host)
	if err != nil || string(got) != "echo:hi" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestServeInboundIPv4(t *testing.T) { testServeInbound(t, "tcp4", "127.0.0.1:0") }

// If nothing listens on 127.0.0.1 for the port, the connection falls back to
// ::1.
func TestServeInboundIPv6Fallback(t *testing.T) { testServeInbound(t, "tcp6", "[::1]:0") }

func TestServeInboundNothingListening(t *testing.T) {
	port := freeAddr(t)
	_, p, _ := net.SplitHostPort(port)
	n, _ := strconv.Atoi(p)
	host, in := inboundPair(t, n)
	go ServeInbound(in)
	host.SetDeadline(time.Now().Add(5 * time.Second))
	if b, err := io.ReadAll(host); err != nil || len(b) != 0 {
		t.Fatalf("got %q, %v; want a closed socket", b, err)
	}
}

func (p *initProc) waitStop() {
	p.t.Helper()
	select {
	case <-p.l.Stopped():
	case <-time.After(10 * time.Second):
		p.t.Fatal("timeout waiting for a stop report")
	}
}

func startOnTerminal(t *testing.T, prog ...string) *initProc {
	slave := openPTY(t)
	return startInitWith(t, freeAddr(t), func(c *exec.Cmd) {
		c.Stdin, c.Stdout = slave, slave
		c.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	}, prog...)
}

// The program stops itself twice. Each stop gives one report, and each resume
// comes through the control channel. The exit code is the own code of the
// program, and the child process of the program runs again too.
func TestStopReportAndResume(t *testing.T) {
	dir := t.TempDir()
	gate, child := filepath.Join(dir, "gate"), filepath.Join(dir, "child")
	p := startOnTerminal(t, "sh", "-c",
		`(while [ ! -e `+gate+` ]; do sleep 0.02; done; echo > `+child+`) &
kill -STOP 0
kill -STOP 0
touch `+gate+`
wait
exit 42`)
	for i := 1; i <= 2; i++ {
		p.waitStop()
		if got := p.l.Stops(); got != i {
			t.Fatalf("Stops = %d, want %d", got, i)
		}
		if err := p.l.SendSignal(unix.SIGCONT); err != nil {
			t.Fatal(err)
		}
	}
	if c := p.wait(); c != 42 {
		t.Fatalf("exit = %d, want 42", c)
	}
	waitFile(t, child)
}

func TestStoppedProgramKilledBySignal(t *testing.T) {
	p := startOnTerminal(t, "sh", "-c", "kill -STOP $$; sleep 30")
	p.waitStop()
	// SIGTERM stays pending for a stopped process, so resume it as well.
	for _, sig := range []unix.Signal{unix.SIGTERM, unix.SIGCONT} {
		if err := p.l.SendSignal(sig); err != nil {
			t.Fatal(err)
		}
	}
	if c := p.wait(); c != 143 {
		t.Fatalf("exit = %d, want 143", c)
	}
}

func TestNoStopReportWithoutTerminal(t *testing.T) {
	p := startInit(t, freeAddr(t), "sh", "-c", `me=$$; (sleep 0.3; kill -CONT $me) & kill -STOP $$; exit 4`)
	if c := p.wait(); c != 4 {
		t.Fatalf("exit = %d, want 4", c)
	}
	// The channel ends after init exits. The host reads every earlier report
	// before that.
	select {
	case <-p.l.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("channel did not close")
	}
	if got := p.l.Stops(); got != 0 {
		t.Fatalf("Stops = %d, want 0", got)
	}
}
