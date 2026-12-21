//go:build integration

package connect

import (
	"bytes"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/r4d01/masen/internal/control"
	"github.com/r4d01/masen/internal/proxy"
	"github.com/r4d01/masen/internal/sandboxinit"
	"github.com/r4d01/masen/internal/spec"
)

// stack starts the real proxy on a control socketpair and the sandbox relay on
// a loopback port. It returns the address of the relay.
func stack(t *testing.T, allow ...string) (*proxy.Proxy, string) {
	t.Helper()
	var al spec.AllowList
	for _, a := range allow {
		e, err := spec.ParseAllow(a)
		if err != nil {
			t.Fatal(err)
		}
		al = append(al, e)
	}
	host, sbxEnd, err := control.Pair()
	if err != nil {
		t.Fatal(err)
	}
	l, err := control.NewListener(host)
	if err != nil {
		t.Fatal(err)
	}
	p := proxy.New(al, net.DefaultResolver)
	go p.Serve(l)
	sb, err := control.NewSandbox(sbxEnd)
	if err != nil {
		t.Fatal(err)
	}
	rl, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go sandboxinit.Relay(rl, sb.SendConn)
	t.Cleanup(func() { rl.Close(); sb.Close(); p.Close(); l.Close() })
	return p, rl.Addr().String()
}

// echoServer echoes each connection back until it is closed.
func echoServer(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); io.Copy(c, c) }()
		}
	}()
	return ln.Addr().String()
}

func splitPort(t *testing.T, addr string) (string, string) {
	t.Helper()
	h, p, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := strconv.Atoi(p); err != nil {
		t.Fatal(err)
	}
	return h, p
}

// startConnect runs __connect against the relay, with pipes for stdin and
// stdout.
func startConnect(addr, relay string) (stdin *io.PipeWriter, stdout *io.PipeReader, stderr *bytes.Buffer, code chan int) {
	h, p, _ := net.SplitHostPort(addr)
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	stderr = &bytes.Buffer{}
	code = make(chan int, 1)
	go func() {
		c := run([]string{"masen", "__connect", h, p}, inR, outW, stderr, relay)
		outW.Close()
		code <- c
	}()
	return inW, outR, stderr, code
}

func TestRelayAllowedConnectAndClose(t *testing.T) {
	echo := echoServer(t)
	p, relay := stack(t, echo)
	stdin, stdout, _, code := startConnect(echo, relay)

	if _, err := stdin.Write([]byte("ping\n")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 5)
	if _, err := io.ReadFull(stdout, buf); err != nil || string(buf) != "ping\n" {
		t.Fatalf("echo = %q, %v", buf, err)
	}
	// The tunnel is open now. A close of the proxy must end it.
	p.Close()
	select {
	case <-code:
	case <-time.After(10 * time.Second):
		t.Fatal("Close did not end the open tunnel")
	}
}

func TestRelayRefusedConnect(t *testing.T) {
	echo := echoServer(t)
	other := echoServer(t) // listening, but not allowed
	p, relay := stack(t, echo)
	stdin, _, stderr, code := startConnect(other, relay)
	defer stdin.Close()

	select {
	case c := <-code:
		if c != 1 {
			t.Errorf("code = %d", c)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no answer")
	}
	if !strings.Contains(stderr.String(), "403") {
		t.Errorf("stderr = %q", stderr.String())
	}
	_, port := splitPort(t, other)
	deadline := time.Now().Add(10 * time.Second)
	for {
		list, _ := p.Refused()
		if len(list) == 1 && list[0].Method == "CONNECT" && strconv.Itoa(list[0].Port) == port {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("refusal not recorded: %+v", list)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
