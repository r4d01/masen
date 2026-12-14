//go:build integration

package forward

import (
	"bytes"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/r4d01/masen/internal/control"
	"github.com/r4d01/masen/internal/sandboxinit"
	"github.com/r4d01/masen/internal/spec"
)

const wait = 10 * time.Second

func freePort(t *testing.T, network, addr string) uint16 {
	t.Helper()
	l, err := net.Listen(network, net.JoinHostPort(addr, "0"))
	if errors.Is(err, syscall.EADDRNOTAVAIL) {
		t.Skipf("%s is not available on this host: %v", addr, err)
	}
	if err != nil {
		t.Fatalf("cannot listen on %s: %v", addr, err)
	}
	defer l.Close()
	return uint16(l.Addr().(*net.TCPAddr).Port)
}

func port(t *testing.T, addr string, host, sandbox uint16) spec.Port {
	t.Helper()
	return spec.Port{
		Entry:    addr + ":" + strconv.Itoa(int(host)),
		Addr:     netip.MustParseAddr(addr),
		HostPort: host, SandboxPort: sandbox,
	}
}

// playInit plays __init: it serves every connection with ServeInbound.
func playInit(port uint16, conn *os.File) error {
	f, err := dupFile(conn)
	if err != nil {
		return err
	}
	go sandboxinit.ServeInbound(control.Inbound{Port: port, Conn: f})
	return nil
}

func dupFile(f *os.File) (*os.File, error) {
	c, err := net.FileConn(f)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	uc := c.(*net.UnixConn)
	return uc.File()
}

// server accepts on addr:p and echoes until the connection ends.
func server(t *testing.T, network, addr string) uint16 {
	t.Helper()
	l, err := net.Listen(network, net.JoinHostPort(addr, "0"))
	if errors.Is(err, syscall.EADDRNOTAVAIL) {
		t.Skipf("%s is not available on this host: %v", addr, err)
	}
	if err != nil {
		t.Fatalf("cannot listen on %s: %v", addr, err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); io.Copy(c, c) }()
		}
	}()
	return uint16(l.Addr().(*net.TCPAddr).Port)
}

func start(t *testing.T, sandbox uint16, send func(uint16, *os.File) error) (*Forwarder, string) {
	t.Helper()
	host := freePort(t, "tcp4", "127.0.0.1")
	f, err := Listen([]spec.Port{port(t, "127.0.0.1", host, sandbox)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	f.Serve(send)
	return f, net.JoinHostPort("127.0.0.1", strconv.Itoa(int(host)))
}

func dial(t *testing.T, addr string) net.Conn {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.SetDeadline(time.Now().Add(wait))
	return c
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(wait)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func expectClosed(t *testing.T, c net.Conn) {
	t.Helper()
	c.SetReadDeadline(time.Now().Add(wait))
	if _, err := c.Read(make([]byte, 1)); err == nil {
		t.Fatal("read succeeded, want closed connection")
	} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatal("connection not closed")
	}
}

func TestBytesBothWaysAndHalfClose(t *testing.T) {
	sp := server(t, "tcp4", "127.0.0.1")
	_, addr := start(t, sp, playInit)
	c := dial(t, addr).(*net.TCPConn)
	if _, err := c.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	c.CloseWrite()
	got, err := io.ReadAll(c)
	if err != nil || string(got) != "hello" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestLargeTransfer(t *testing.T) {
	sp := server(t, "tcp4", "127.0.0.1")
	_, addr := start(t, sp, playInit)
	c := dial(t, addr).(*net.TCPConn)
	data := bytes.Repeat([]byte("0123456789abcdef"), 1<<20/16*8) // 8 MiB
	go func() { c.Write(data); c.CloseWrite() }()
	got, err := io.ReadAll(c)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("transfer differs: %d bytes, %v", len(got), err)
	}
}

func TestIPv6Fallback(t *testing.T) {
	sp := server(t, "tcp6", "::1")
	_, addr := start(t, sp, playInit)
	c := dial(t, addr)
	c.Write([]byte("x"))
	b := make([]byte, 1)
	if _, err := io.ReadFull(c, b); err != nil || b[0] != 'x' {
		t.Fatalf("got %q, %v", b, err)
	}
}

func TestIPv4Preferred(t *testing.T) {
	l4, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l4.Close()
	p := uint16(l4.Addr().(*net.TCPAddr).Port)
	l6, err := net.Listen("tcp6", "[::1]:"+strconv.Itoa(int(p)))
	if err != nil {
		t.Skipf("no IPv6 loopback or port taken: %v", err)
	}
	defer l6.Close()
	got := make(chan string, 2)
	for name, l := range map[string]net.Listener{"v4": l4, "v6": l6} {
		go func() {
			c, err := l.Accept()
			if err == nil {
				got <- name
				c.Close()
			}
		}()
	}
	_, addr := start(t, p, playInit)
	dial(t, addr)
	select {
	case n := <-got:
		if n != "v4" {
			t.Fatalf("reached %s, want v4", n)
		}
	case <-time.After(wait):
		t.Fatal("no server reached")
	}
}

func TestNoServerClosesConnection(t *testing.T) {
	sp := freePort(t, "tcp4", "127.0.0.1")
	_, addr := start(t, sp, playInit)
	expectClosed(t, dial(t, addr))
}

func TestSendFailureClosesAndFreesSlot(t *testing.T) {
	f, addr := start(t, 1, func(uint16, *os.File) error { return errors.New("gone") })
	for i := 0; i < MaxOpen+5; i++ {
		expectClosed(t, dial(t, addr))
	}
	if f.Dropped() != 0 {
		t.Fatalf("Dropped = %d, want 0", f.Dropped())
	}
}

func TestCap(t *testing.T) {
	sp := server(t, "tcp4", "127.0.0.1")
	f, addr := start(t, sp, playInit)
	var open []net.Conn
	for i := 0; i < MaxOpen; i++ {
		c := dial(t, addr)
		c.Write([]byte("x"))
		if _, err := io.ReadFull(c, make([]byte, 1)); err != nil {
			t.Fatal(err)
		}
		open = append(open, c)
	}
	extra := dial(t, addr)
	expectClosed(t, extra)
	eventually(t, "dropped count", func() bool { return f.Dropped() == 1 })
	open[0].Close()
	eventually(t, "a freed slot", func() bool {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			return false
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(wait))
		c.Write([]byte("y"))
		_, err = io.ReadFull(c, make([]byte, 1))
		return err == nil
	})
}

func TestListenErrors(t *testing.T) {
	held, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	hp := uint16(held.Addr().(*net.TCPAddr).Port)
	first := freePort(t, "tcp4", "127.0.0.1")

	p1 := port(t, "127.0.0.1", first, 3000)
	pBusy := port(t, "127.0.0.1", hp, 3000)
	_, err = Listen([]spec.Port{p1, pBusy})
	want := `port "127.0.0.1:` + strconv.Itoa(int(hp)) + `": cannot open 127.0.0.1:` + strconv.Itoa(int(hp)) +
		` on the host: address already in use; stop the program using it or choose another host port with HOSTPORT:3000`
	if err == nil || err.Error() != want {
		t.Fatalf("got %v\nwant %s", err, want)
	}
	// the first port was closed again
	l, err := net.Listen("tcp4", p1.Addr.String()+":"+strconv.Itoa(int(first)))
	if err != nil {
		t.Fatalf("first port still open: %v", err)
	}
	l.Close()

	pBad := port(t, "192.0.2.1", first, 3000)
	_, err = Listen([]spec.Port{pBad})
	want = `port "192.0.2.1:` + strconv.Itoa(int(first)) + `": cannot open 192.0.2.1:` + strconv.Itoa(int(first)) +
		` on the host: cannot assign requested address; use an address this host has, or 0.0.0.0`
	if err == nil || err.Error() != want {
		t.Fatalf("got %v\nwant %s", err, want)
	}
}

func TestListenPrivilegedPort(t *testing.T) {
	if l, err := net.Listen("tcp4", "127.0.0.1:80"); err == nil {
		l.Close()
		t.Skip("port 80 can be opened here (root or low ip_unprivileged_port_start)")
	}
	_, err := Listen([]spec.Port{port(t, "127.0.0.1", 80, 8080)})
	want := `port "127.0.0.1:80": cannot open 127.0.0.1:80 on the host: permission denied; choose a host port from 1024 up, for example 8080:8080`
	if err == nil || err.Error() != want {
		t.Fatalf("got %v\nwant %s", err, want)
	}
}

func TestClose(t *testing.T) {
	sp := server(t, "tcp4", "127.0.0.1")
	f, addr := start(t, sp, playInit)
	c := dial(t, addr)
	c.Write([]byte("x"))
	if _, err := io.ReadFull(c, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { f.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(wait):
		t.Fatal("Close did not return")
	}
	expectClosed(t, c)
	l, err := net.Listen("tcp4", addr)
	if err != nil {
		t.Fatalf("port not closed: %v", err)
	}
	l.Close()
}
