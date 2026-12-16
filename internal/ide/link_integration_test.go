//go:build integration

package ide_test

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/r4d01/masen/internal/control"
	"github.com/r4d01/masen/internal/ide"
	"github.com/r4d01/masen/internal/sandboxinit"
)

// wsServer answers an upgrade request with 101 and then echoes raw bytes. It
// counts the connections it accepted.
type wsServer struct {
	l     net.Listener
	conns atomic.Int32
}

func newWSServer(t *testing.T) *wsServer {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &wsServer{l: l}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			s.conns.Add(1)
			go serveWS(c)
		}
	}()
	return s
}

func (s *wsServer) port() uint16 {
	return uint16(s.l.Addr().(*net.TCPAddr).Port)
}

func serveWS(c net.Conn) {
	defer c.Close()
	br := bufio.NewReader(c)
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return
		}
		if line == "\r\n" {
			break
		}
	}
	io.WriteString(c, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
	io.Copy(c, br)
	c.(*net.TCPConn).CloseWrite()
}

// rig connects a sandbox-side relay to a host-side link for one port.
type rig struct {
	relayAddr string
	link      *ide.Link
	l         *control.Listener
	served    chan struct{}
}

func newRig(t *testing.T, port uint16) *rig {
	t.Helper()
	h, s, err := control.Pair()
	if err != nil {
		t.Fatal(err)
	}
	l, err := control.NewListener(h, true)
	if err != nil {
		t.Fatal(err)
	}
	sb, err := control.NewSandbox(s)
	if err != nil {
		t.Fatal(err)
	}
	rl, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{relayAddr: rl.Addr().String(), link: ide.NewLink(port), l: l, served: make(chan struct{})}
	go func() { r.link.Serve(l.IDE()); close(r.served) }()
	go sandboxinit.Relay(rl, sb.SendIDE)
	t.Cleanup(func() { rl.Close(); sb.Close(); l.Close(); r.link.Close() })
	return r
}

func TestLinkBothWaysAndOnlyThePort(t *testing.T) {
	chosen, other := newWSServer(t), newWSServer(t)
	r := newRig(t, chosen.port())

	c, err := net.Dial("tcp", r.relayAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(30 * time.Second))
	io.WriteString(c, "GET / HTTP/1.1\r\nHost: x\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
	br := bufio.NewReader(c)
	status, err := br.ReadString('\n')
	if err != nil || !strings.HasPrefix(status, "HTTP/1.1 101") {
		t.Fatalf("status %q, %v", status, err)
	}
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if line == "\r\n" {
			break
		}
	}
	payload := bytes.Repeat([]byte("0123456789abcdef"), 1<<18) // 4 MiB
	go func() {
		c.Write(payload)
		c.(*net.TCPConn).CloseWrite()
	}()
	got, err := io.ReadAll(br)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("echo: %d bytes, %v", len(got), err)
	}
	c.Close()

	r.l.Close()
	r.link.Close()
	<-r.served
	if n := other.conns.Load(); n != 0 {
		t.Errorf("the other server saw %d connections", n)
	}
	if n := chosen.conns.Load(); n != 1 {
		t.Errorf("the chosen server saw %d connections", n)
	}
}

func TestLinkNoServer(t *testing.T) {
	// A port with nothing listening.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dead := uint16(l.Addr().(*net.TCPAddr).Port)
	l.Close()
	r := newRig(t, dead)
	for i := 0; i < 2; i++ {
		c, err := net.Dial("tcp", r.relayAddr)
		if err != nil {
			t.Fatal(err)
		}
		c.SetReadDeadline(time.Now().Add(10 * time.Second))
		if _, err := c.Read(make([]byte, 1)); err != io.EOF {
			t.Fatalf("read: %v, want EOF", err)
		}
		c.Close()
	}
	select {
	case <-r.served:
		t.Fatal("the link stopped serving")
	default:
	}
}

func TestLinkCloseWaits(t *testing.T) {
	s := newWSServer(t)
	r := newRig(t, s.port())
	c, err := net.Dial("tcp", r.relayAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	io.WriteString(c, "GET / HTTP/1.1\r\n\r\n")
	c.SetReadDeadline(time.Now().Add(10 * time.Second))
	if _, err := bufio.NewReader(c).ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	r.l.Close()
	done := make(chan struct{})
	go func() { r.link.Close(); <-r.served; close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Close did not return with a connection open")
	}
}

func TestLinkCloseCancelsDial(t *testing.T) {
	r := newRig(t, 1)
	dialing := make(chan struct{})
	r.link.SetDial(func(ctx context.Context, addr string) (net.Conn, error) {
		close(dialing)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	before := runtime.NumGoroutine()
	c, err := net.Dial("tcp", r.relayAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	io.WriteString(c, "GET / HTTP/1.1\r\n\r\n")
	select {
	case <-dialing:
	case <-time.After(10 * time.Second):
		t.Fatal("no dial started")
	}
	r.l.Close()
	start := time.Now()
	r.link.Close()
	if d := time.Since(start); d > time.Second {
		t.Fatalf("Close took %v", d)
	}
	c.SetReadDeadline(time.Now().Add(10 * time.Second))
	if _, err := c.Read(make([]byte, 1)); err == nil {
		t.Fatal("the sandbox connection is still open")
	}
	<-r.served
	for deadline := time.Now().Add(10 * time.Second); runtime.NumGoroutine() > before; {
		if time.Now().After(deadline) {
			t.Fatalf("goroutines left: %d, before %d", runtime.NumGoroutine(), before)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
