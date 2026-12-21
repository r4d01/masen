//go:build e2e

package e2e

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"net"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// Warning for each command below that connects to a test server on 127.0.0.1 of the host.
// The sandbox sets NO_PROXY and no_proxy to "localhost,127.0.0.1,::1".
// Then curl and git connect to 127.0.0.1 directly, in the empty loopback of the
// sandbox, and fail. Those commands clear both variables (netNoNoProxy).
// Then they use the proxy.
const netNoNoProxy = "env -u NO_PROXY -u no_proxy "

// netServer is a test HTTP(S) server on the loopback of the host. It records the
// Host header of each request.
type netServer struct {
	*httptest.Server
	mu    sync.Mutex
	hosts []string
}

func (s *netServer) seenHosts() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.hosts...)
}

func netNewServer(t *testing.T, tls bool) *netServer {
	t.Helper()
	s := &netServer{}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.hosts = append(s.hosts, r.Host)
		s.mu.Unlock()
		fmt.Fprint(w, "masen-e2e-body")
	})
	if tls {
		s.Server = httptest.NewTLSServer(h)
	} else {
		s.Server = httptest.NewServer(h)
	}
	t.Cleanup(s.Close)
	return s
}

// netAddr returns the "127.0.0.1:port" address of a test server.
func netAddr(s *httptest.Server) string { return s.Listener.Addr().String() }

// netDeadPort returns a loopback port that has no listener.
func netDeadPort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	return addr
}

// netProject writes the project file "net" that allows the given entries.
func netProject(t *testing.T, e *testEnv, allow ...string) {
	t.Helper()
	var b strings.Builder
	b.WriteString("allow:\n")
	for _, a := range allow {
		fmt.Fprintf(&b, "  - %q\n", a)
	}
	e.writeProject(t, b.String())
}

// netRun runs script with sh -c in the sandbox. Then it checks that the temporary
// HOME (with the working directory) is the same on the host.
func netRun(t *testing.T, e *testEnv, extra []string, script string) result {
	t.Helper()
	before := listing(t, e.Home)
	r := netRunNoCheck(t, e, extra, script)
	sameListing(t, e.Home, before)
	return r
}

// netRunNoCheck is netRun for a test that changes the working directory on
// purpose. That test checks the host itself.
func netRunNoCheck(t *testing.T, e *testEnv, extra []string, script string) result {
	t.Helper()
	args := append([]string(nil), extra...)
	args = append(args, "sh", "-c", script)
	return run(t, e, args...)
}

// netRefused returns the part of stderr after "Refused requests:", or "".
func netRefused(stderr string) string {
	_, after, ok := strings.Cut(stderr, "Refused requests:")
	if !ok {
		return ""
	}
	return after
}

func netNeed(t *testing.T, what string) {
	t.Helper()
	if _, err := exec.LookPath(what); err != nil {
		t.Skipf("%s not found on the host", what)
	}
}

func netCode(t *testing.T, r result, want string) {
	t.Helper()
	if r.Code != 0 || strings.TrimSpace(r.Stdout) != want {
		t.Errorf("exit %d, stdout %q, want %q\nstderr: %s", r.Code, r.Stdout, want, r.Stderr)
	}
}

func TestNetCurlHTTP(t *testing.T) {
	netNeed(t, "curl")
	e := newEnv(t)
	srv := netNewServer(t, false)
	netProject(t, e, netAddr(srv.Server))
	r := netRun(t, e, nil, netNoNoProxy+"curl -sS -m 20 http://"+netAddr(srv.Server)+"/x")
	netCode(t, r, "masen-e2e-body")
	if h := srv.seenHosts(); len(h) != 1 || h[0] != netAddr(srv.Server) {
		t.Errorf("server saw Host %v, want [%s]", h, netAddr(srv.Server))
	}
	if strings.Contains(r.Stderr, "Refused requests:") {
		t.Errorf("unexpected refusals:\n%s", r.Stderr)
	}
}

// netWriteCert writes the certificate of the server as PEM to a new directory below
// /tmp of the host. It returns the file.
func netWriteCert(t *testing.T, s *httptest.Server) string {
	t.Helper()
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw})
	p := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(p, pemBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestNetCurlHTTPS(t *testing.T) {
	netNeed(t, "curl")
	e := newEnv(t)
	srv := netNewServer(t, true)
	ca := netWriteCert(t, srv.Server)
	netProject(t, e, netAddr(srv.Server))
	r := netRun(t, e, []string{"--mount", ca + ":ro"},
		netNoNoProxy+"curl -sS -m 20 --cacert "+ca+" https://"+netAddr(srv.Server)+"/x")
	netCode(t, r, "masen-e2e-body")
	if h := srv.seenHosts(); len(h) != 1 || h[0] != netAddr(srv.Server) {
		t.Errorf("server saw Host %v, want [%s]", h, netAddr(srv.Server))
	}
}

func TestNetGitHTTPS(t *testing.T) {
	netNeed(t, "git")
	// Create a bare repository with one commit, outside the working directory.
	gitEnv := append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	git := func(dir string, args ...string) string {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = dir
		c.Env = gitEnv
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	root := t.TempDir()
	bare := filepath.Join(root, "repo.git")
	work := filepath.Join(root, "work")
	if err := os.Mkdir(work, 0o755); err != nil {
		t.Fatal(err)
	}
	git(root, "init", "--bare", "-b", "main", bare)
	git(work, "init", "-b", "main")
	if err := os.WriteFile(filepath.Join(work, "hello.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(work, "add", "hello.txt")
	git(work, "commit", "-m", "first commit")
	git(work, "push", bare, "main")
	want := git(work, "rev-parse", "HEAD")
	execPath := git(root, "--exec-path")
	backend := filepath.Join(execPath, "git-http-backend")
	if _, err := os.Stat(backend); err != nil {
		t.Skipf("git-http-backend not available: %v", err)
	}

	srv := httptest.NewTLSServer(&cgi.Handler{
		Path: backend,
		Env:  []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null"},
	})
	t.Cleanup(srv.Close)
	ca := netWriteCert(t, srv)
	e := newEnv(t)
	netProject(t, e, netAddr(srv))
	// The clone is the one deliberate change, so the test does not compare the working directory.
	// It compares the rest of the temporary HOME (the config directory).
	before := listing(t, e.ConfigDir)
	r := netRunNoCheck(t, e, []string{"--mount", ca + ":ro"},
		netNoNoProxy+"git -c http.sslCAInfo="+ca+" clone -q https://"+netAddr(srv)+"/repo.git . && git rev-parse HEAD && cat hello.txt")
	if r.Code != 0 {
		t.Fatalf("git clone failed: exit %d\nstdout: %s\nstderr: %s", r.Code, r.Stdout, r.Stderr)
	}
	if !strings.Contains(r.Stdout, want) || !strings.Contains(r.Stdout, "hello") {
		t.Errorf("clone is missing the commit %s or file; stdout: %q", want, r.Stdout)
	}
	sameListing(t, e.ConfigDir, before)
	if _, err := os.Stat(filepath.Join(e.WorkDir, "hello.txt")); err != nil {
		t.Errorf("cloned file is missing on the host: %v", err)
	}
}

// A TCP server sends an SSH banner and then closes.
func netBannerServer(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				fmt.Fprint(c, "SSH-2.0-masen-e2e\r\n")
				c.SetReadDeadline(time.Now().Add(5 * time.Second))
				buf := make([]byte, 256)
				c.Read(buf) // wait for the banner of the client, then close
			}()
		}
	}()
	return l.Addr().String()
}

func TestNetSSHProxyCommand(t *testing.T) {
	netNeed(t, "ssh")
	if _, err := os.Stat("/etc/ssh/ssh_config"); err != nil {
		t.Skip("the host has no /etc/ssh/ssh_config, so masen generates none")
	}
	addr := netBannerServer(t)
	_, port, _ := net.SplitHostPort(addr)
	e := newEnv(t)
	netProject(t, e, addr)

	// On Debian and Ubuntu, the host file includes ssh_config.d files that root owns.
	// In the sandbox, ssh refuses them ("Bad owner or permissions"), because root
	// shows as nobody. Masen removes the Include lines, so ssh works.
	if host, _ := os.ReadFile("/etc/ssh/ssh_config"); regexp.MustCompile(`(?im)^[ \t]*include[ \t=]`).Match(host) {
		r := netRun(t, e, nil, "cat /etc/ssh/ssh_config")
		if r.Code != 0 || !strings.Contains(r.Stdout, "# masen: dropped: ") {
			t.Errorf("no dropped Include in the generated ssh_config: exit %d\nstdout: %s\nstderr: %s", r.Code, r.Stdout, r.Stderr)
		}
	}
	r := netRun(t, e, nil, "ssh -G 127.0.0.1")
	if r.Code != 0 || !strings.Contains(r.Stdout, "proxycommand /run/masen/masen __connect %h %p") {
		t.Errorf("ssh -G: exit %d, no ProxyCommand line\nstdout: %s\nstderr: %s", r.Code, r.Stdout, r.Stderr)
	}

	// There is no real ssh server, so ssh fails. Its debug output shows the
	// banner. This proves the route through __connect, the relay and the proxy.
	r = netRun(t, e, nil, "ssh -v -o BatchMode=yes -o ConnectTimeout=20 -p "+port+" 127.0.0.1 true 2>&1; true")
	if !strings.Contains(r.Stdout, "remote software version masen-e2e") {
		t.Errorf("the banner of the test server did not arrive through the tunnel:\n%s\n%s", r.Stdout, r.Stderr)
	}
	if strings.Contains(r.Stderr, "Refused requests:") {
		t.Errorf("unexpected refusals:\n%s", r.Stderr)
	}
}

func TestNetRefusals(t *testing.T) {
	netNeed(t, "curl")
	const status = "-sS -m 20 -o /dev/null -w '%{http_code}' "

	t.Run("host not on the list", func(t *testing.T) {
		e := newEnv(t)
		srv := netNewServer(t, false)
		netProject(t, e, netAddr(srv.Server))
		r := netRun(t, e, nil, "curl "+status+"http://example.invalid/")
		netCode(t, r, "403")
		if !strings.Contains(netRefused(r.Stderr), "example.invalid:80") {
			t.Errorf("refusal not listed:\n%s", r.Stderr)
		}
	})

	t.Run("allowed host on another port", func(t *testing.T) {
		e := newEnv(t)
		allowed := netNewServer(t, false)
		other := netNewServer(t, false)
		netProject(t, e, netAddr(allowed.Server))
		r := netRun(t, e, nil, netNoNoProxy+"curl "+status+"http://"+netAddr(other.Server)+"/")
		netCode(t, r, "403")
		if !strings.Contains(netRefused(r.Stderr), netAddr(other.Server)) {
			t.Errorf("refusal not listed:\n%s", r.Stderr)
		}
		if len(other.seenHosts()) != 0 {
			t.Errorf("the refused server was reached: %v", other.seenHosts())
		}
	})

	t.Run("localhost entry does not lift the address filter", func(t *testing.T) {
		e := newEnv(t)
		srv := netNewServer(t, false)
		_, port, _ := net.SplitHostPort(netAddr(srv.Server))
		netProject(t, e, "localhost:"+port)
		r := netRun(t, e, nil, netNoNoProxy+"curl "+status+"http://localhost:"+port+"/")
		netCode(t, r, "403")
		if !strings.Contains(netRefused(r.Stderr), "localhost:"+port) {
			t.Errorf("refusal not listed:\n%s", r.Stderr)
		}
		if len(srv.seenHosts()) != 0 {
			t.Errorf("the server was reached through a name: %v", srv.seenHosts())
		}
	})

	t.Run("same server allowed as an IP literal works", func(t *testing.T) {
		e := newEnv(t)
		srv := netNewServer(t, false)
		netProject(t, e, netAddr(srv.Server))
		r := netRun(t, e, nil, netNoNoProxy+"curl "+status+"http://"+netAddr(srv.Server)+"/")
		netCode(t, r, "200")
		if strings.Contains(r.Stderr, "Refused requests:") {
			t.Errorf("unexpected refusals:\n%s", r.Stderr)
		}
	})

	t.Run("other internal address", func(t *testing.T) {
		e := newEnv(t)
		srv := netNewServer(t, false)
		_, port, _ := net.SplitHostPort(netAddr(srv.Server))
		// Permission for 127.0.0.1 does not give permission for 127.0.0.2.
		netProject(t, e, netAddr(srv.Server))
		r := netRun(t, e, nil, netNoNoProxy+"curl "+status+"http://127.0.0.2:"+port+"/")
		netCode(t, r, "403")
		if !strings.Contains(netRefused(r.Stderr), "127.0.0.2:"+port) {
			t.Errorf("refusal not listed:\n%s", r.Stderr)
		}
	})
}

// An allowed request that fails upstream gives a 502 and not a refusal.
func TestNetUpstreamFailure(t *testing.T) {
	netNeed(t, "curl")
	e := newEnv(t)
	dead := netDeadPort(t)
	netProject(t, e, dead)
	r := netRun(t, e, nil, netNoNoProxy+"curl -sS -m 30 -o /dev/null -w '%{http_code}' http://"+dead+"/")
	netCode(t, r, "502")
	// The summary lists the allowed addresses too, so look only after the
	// "Refused requests:" heading.
	if strings.Contains(r.Stderr, "Refused requests:") {
		t.Errorf("an upstream failure was reported as a refusal:\n%s", netRefused(r.Stderr))
	}
}

func TestNetNoDNSNoDirectConnections(t *testing.T) {
	netNeed(t, "curl")
	netNeed(t, "getent")
	e := newEnv(t)
	srv := netNewServer(t, false)
	netProject(t, e, netAddr(srv.Server))

	r := netRun(t, e, nil, "getent hosts example.com")
	if r.Code == 0 {
		t.Errorf("a name resolved inside the sandbox: %q", r.Stdout)
	}

	// The loopback of the sandbox has no server on the port of the host test server.
	r = netRun(t, e, nil, "curl --noproxy '*' -sS -m 20 http://"+netAddr(srv.Server)+"/")
	if r.Code == 0 {
		t.Errorf("direct connection to the host's loopback worked: %q", r.Stdout)
	}
	if len(srv.seenHosts()) != 0 {
		t.Errorf("the host test server was reached directly: %v", srv.seenHosts())
	}

	// There is no route out. Curl exits at once with code 7 (cannot connect) and not 28 (timeout).
	start := time.Now()
	r = netRun(t, e, nil, "curl --noproxy '*' -sS -m 20 http://192.0.2.1/; echo exit=$?")
	if !strings.Contains(r.Stdout, "exit=7") {
		t.Errorf("direct connection to 192.0.2.1: stdout %q, stderr %q, want curl exit 7", r.Stdout, r.Stderr)
	}
	if d := time.Since(start); d > 15*time.Second {
		t.Errorf("the connection attempt took %v, want an immediate failure", d)
	}
}

func TestNetAbstractSocketUnreachable(t *testing.T) {
	netNeed(t, "curl")
	var rnd [8]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		t.Fatal(err)
	}
	name := "masen-e2e-" + hex.EncodeToString(rnd[:])
	l, err := net.Listen("unix", "@"+name)
	if err != nil {
		t.Fatalf("listening on an abstract socket: %v", err)
	}
	hs := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "abstract-ok")
	})}
	go hs.Serve(l)
	t.Cleanup(func() { hs.Close() })

	// Control: the host can reach the socket.
	out, err := exec.Command("curl", "-sS", "-m", "20", "--abstract-unix-socket", name, "http://localhost/").CombinedOutput()
	if err != nil || string(out) != "abstract-ok" {
		t.Fatalf("control request on the host failed: %v %q", err, out)
	}

	e := newEnv(t)
	netProject(t, e, "example.invalid")
	r := netRun(t, e, nil, "curl --noproxy '*' -sS -m 20 --abstract-unix-socket "+name+" http://localhost/; echo exit=$?")
	if strings.Contains(r.Stdout, "abstract-ok") || strings.Contains(r.Stdout, "exit=0") {
		t.Errorf("the host's abstract socket was reachable from the sandbox: %q", r.Stdout)
	}
}
