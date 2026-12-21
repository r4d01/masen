package pipe

import (
	"io"
	"net"
	"testing"
	"time"
)

// tcpPair returns the two ends of a loopback TCP connection.
func tcpPair(t *testing.T) (client, server *net.TCPConn) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	ch := make(chan net.Conn, 1)
	go func() {
		c, _ := l.Accept()
		ch <- c
	}()
	c, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	s := <-ch
	t.Cleanup(func() { c.Close(); s.Close() })
	return c.(*net.TCPConn), s.(*net.TCPConn)
}

func TestJoin(t *testing.T) {
	// left <-> a  Join  b <-> right
	left, a := tcpPair(t)
	b, right := tcpPair(t)
	done := make(chan struct{})
	go func() { Join(a, b); close(done) }()

	read := func(c net.Conn, n int) string {
		buf := make([]byte, n)
		c.SetReadDeadline(time.Now().Add(5 * time.Second))
		if _, err := io.ReadFull(c, buf); err != nil {
			t.Fatal(err)
		}
		return string(buf)
	}

	left.Write([]byte("ping"))
	if got := read(right, 4); got != "ping" {
		t.Fatalf("right got %q", got)
	}
	right.Write([]byte("pong"))
	if got := read(left, 4); got != "pong" {
		t.Fatalf("left got %q", got)
	}

	// A half-close from left reaches right as EOF. The other direction still
	// works.
	left.CloseWrite()
	right.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := right.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("right read after half-close: %v, want EOF", err)
	}
	select {
	case <-done:
		t.Fatal("Join returned before both directions ended")
	default:
	}
	right.Write([]byte("late"))
	if got := read(left, 4); got != "late" {
		t.Fatalf("left got %q", got)
	}

	right.CloseWrite()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Join did not return")
	}
	// Both joined connections are closed.
	for _, c := range []net.Conn{a, b} {
		if _, err := c.Write([]byte("x")); err == nil {
			t.Error("write to a closed connection succeeded")
		}
	}
}
