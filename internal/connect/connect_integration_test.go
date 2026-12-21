//go:build integration

package connect

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// fakeProxy accepts one connection, reads the request head and then calls fn.
func fakeProxy(t *testing.T, fn func(c net.Conn, br *bufio.Reader, head string)) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		var head strings.Builder
		br := bufio.NewReader(c)
		for {
			l, err := br.ReadString('\n')
			if err != nil {
				return
			}
			head.WriteString(l)
			if l == "\r\n" {
				break
			}
		}
		fn(c, br, head.String())
	}()
	return ln.Addr().String()
}

func TestTunnelEcho(t *testing.T) {
	var gotHead string
	addr := fakeProxy(t, func(c net.Conn, br *bufio.Reader, head string) {
		gotHead = head
		// 200 and the first data in one write.
		c.Write([]byte("HTTP/1.1 200 Connection established\r\n\r\nhello "))
		_, _ = io.Copy(c, br) // echo until the client closes its write side
	})
	var out, errb bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- run([]string{"masen", "__connect", "::1", "22"}, strings.NewReader("ping"), &out, &errb, addr)
	}()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("code %d: %s", code, errb.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timeout")
	}
	if out.String() != "hello ping" {
		t.Fatalf("stdout %q", out.String())
	}
	if !strings.HasPrefix(gotHead, "CONNECT [::1]:22 HTTP/1.1\r\n") {
		t.Fatalf("request %q", gotHead)
	}
}

func TestRefusal403(t *testing.T) {
	addr := fakeProxy(t, func(c net.Conn, _ *bufio.Reader, _ string) {
		body := "host not allowed \x1b[31m\n"
		io.WriteString(c, "HTTP/1.1 403 Forbidden\r\nContent-Length: 22\r\nConnection: close\r\n\r\n"+body)
	})
	var out, errb bytes.Buffer
	code := run([]string{"masen", "__connect", "evil.example", "22"}, strings.NewReader(""), &out, &errb, addr)
	if code != 1 {
		t.Fatalf("code %d", code)
	}
	if out.Len() != 0 {
		t.Fatalf("stdout %q", out.String())
	}
	want := `masen: 403 Forbidden: host not allowed \x1b[31m`
	if strings.TrimSpace(errb.String()) != want {
		t.Fatalf("stderr %q", errb.String())
	}
}
