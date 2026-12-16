//go:build e2e

package e2e

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

// ideServer is an HTTP server on the host's 127.0.0.1, on a port from 10000
// up, that counts the connections it accepted.
type ideServer struct {
	port  int
	conns atomic.Int32
}

func newIDEServer(t *testing.T) *ideServer {
	t.Helper()
	var l net.Listener
	for i := 0; i < 50; i++ {
		c, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		if p := c.Addr().(*net.TCPAddr).Port; p >= 10000 {
			l = c
			break
		}
		c.Close()
	}
	if l == nil {
		t.Skip("no free host port from 10000 up")
	}
	s := &ideServer{port: l.Addr().(*net.TCPAddr).Port}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "masen-ide-body")
	}))
	srv.Listener.Close()
	srv.Listener = l
	srv.Config.ConnState = func(_ net.Conn, st http.ConnState) {
		if st == http.StateNew {
			s.conns.Add(1)
		}
	}
	srv.Start()
	t.Cleanup(srv.Close)
	return s
}

// writeLock writes ~/.claude/ide/<port>.lock in the test's home.
func writeLock(t *testing.T, e *testEnv, port, pid int, workspace string) string {
	t.Helper()
	dir := filepath.Join(e.Home, ".claude", "ide")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, strconv.Itoa(port)+".lock")
	body := fmt.Sprintf(`{"pid":%d,"workspaceFolders":[%q],"ideName":"Visual Studio Code","authToken":"secret"}`, pid, workspace)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

const ideProfile = "claude:\n  ide: true\n"

func curlIDE(port int) string {
	return "curl -sS -m 10 --noproxy '*' http://127.0.0.1:" + strconv.Itoa(port) + "/"
}

func TestIDELinkReachesOnlyTheChosenPort(t *testing.T) {
	netNeed(t, "curl")
	e := newEnv(t)
	chosen, other := newIDEServer(t), newIDEServer(t)
	lock := writeLock(t, e, chosen.port, os.Getpid(), e.Project)
	e.writeProfile(t, ideProfile)

	r := run(t, e, "sh", "-c", curlIDE(chosen.port))
	if r.Code != 0 || r.Stdout != "masen-ide-body" {
		t.Fatalf("exit %d, stdout %q\nstderr: %s", r.Code, r.Stdout, r.Stderr)
	}
	for _, want := range []string{
		fmt.Sprintf("IDE: VS Code on 127.0.0.1:%d (%s)", chosen.port, lock),
		filepath.Join(e.Home, ".claude", "ide") + "  ro  claude: ide",
	} {
		if !strings.Contains(r.Stderr, want) {
			t.Errorf("summary lacks %q:\n%s", want, r.Stderr)
		}
	}

	r = run(t, e, "sh", "-c", curlIDE(other.port))
	if r.Code == 0 {
		t.Errorf("the other server was reachable: %q", r.Stdout)
	}
	if n := other.conns.Load(); n != 0 {
		t.Errorf("the other server saw %d connections", n)
	}
}

func TestIDELockFolderIsReadOnlyInside(t *testing.T) {
	e := newEnv(t)
	srv := newIDEServer(t)
	lock := writeLock(t, e, srv.port, os.Getpid(), e.Project)
	e.writeProfile(t, ideProfile)
	dir := filepath.Dir(lock)

	r := run(t, e, "sh", "-c", "cat '"+lock+"' >/dev/null && ! echo x >> '"+lock+"' && ! touch '"+dir+"/20000.lock' && ! rm '"+lock+"'")
	if r.Code != 0 {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", r.Code, r.Stdout, r.Stderr)
	}
	if _, err := os.Stat(dir + "/20000.lock"); err == nil {
		t.Error("a lock file was planted")
	}
}

func TestIDENoWindow(t *testing.T) {
	netNeed(t, "curl")
	dead := exec.Command("true")
	if err := dead.Run(); err != nil {
		t.Fatal(err)
	}
	for name, setup := range map[string]func(t *testing.T, e *testEnv, port int){
		"dead pid":     func(t *testing.T, e *testEnv, port int) { writeLock(t, e, port, dead.Process.Pid, e.Project) },
		"other folder": func(t *testing.T, e *testEnv, port int) { writeLock(t, e, port, os.Getpid(), "/elsewhere") },
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			srv := newIDEServer(t)
			setup(t, e, srv.port)
			e.writeProfile(t, ideProfile)
			r := run(t, e, "sh", "-c", curlIDE(srv.port))
			if r.Code == 0 {
				t.Errorf("connected: %q", r.Stdout)
			}
			if want := "IDE: no VS Code window for " + e.Project; !strings.Contains(r.Stderr, want) {
				t.Errorf("summary lacks %q:\n%s", want, r.Stderr)
			}
			if strings.Contains(r.Stderr, "claude: ide") {
				t.Errorf("a mount was added:\n%s", r.Stderr)
			}
			if n := srv.conns.Load(); n != 0 {
				t.Errorf("the server saw %d connections", n)
			}
			// The run itself started: the sandbox answered.
			if r := run(t, e, "true"); r.Code != 0 {
				t.Errorf("run without a window: exit %d\n%s", r.Code, r.Stderr)
			}
		})
	}
}

func TestIDEPortClash(t *testing.T) {
	e := newEnv(t)
	srv := newIDEServer(t)
	writeLock(t, e, srv.port, os.Getpid(), e.Project)
	e.writeProfile(t, ideProfile)
	r := run(t, e, "--port", fmt.Sprintf("%d:%d", freePort(t, "tcp", "127.0.0.1:0"), srv.port), "true")
	if r.Code != 125 || !strings.Contains(r.Stderr, fmt.Sprintf("sandbox port %d is the VS Code window's port (claude: ide, ", srv.port)) {
		t.Fatalf("exit %d\nstderr: %s", r.Code, r.Stderr)
	}
	if strings.Contains(r.Stderr, "IDE:") {
		t.Errorf("a summary was printed:\n%s", r.Stderr)
	}
}

func TestIDEWritableLockFolder(t *testing.T) {
	for _, withLock := range []bool{true, false} {
		e := newEnv(t)
		if withLock {
			writeLock(t, e, 12345, os.Getpid(), e.Project)
		} else if err := os.MkdirAll(filepath.Join(e.Home, ".claude"), 0o700); err != nil {
			t.Fatal(err)
		}
		e.writeProfile(t, ideProfile+"mounts:\n  ~/.claude: rw\n")
		r := run(t, e, "true")
		want := filepath.Join(e.Home, ".claude", "ide") + ` would be writable inside the sandbox through "~/.claude" (profile, rw)`
		if r.Code != 125 || !strings.Contains(r.Stderr, want) || strings.Contains(r.Stderr, "IDE:") {
			t.Errorf("lock %v: exit %d\nstderr: %s", withLock, r.Code, r.Stderr)
		}

		e.writeProfile(t, "mounts:\n  ~/.claude: rw\n")
		if r := run(t, e, "true"); r.Code != 0 {
			t.Errorf("lock %v, ide off: exit %d\nstderr: %s", withLock, r.Code, r.Stderr)
		}
	}
}
