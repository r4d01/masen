// Package connect is the SSH connect helper (role __connect). It opens an HTTP
// CONNECT tunnel through the relay in the sandbox and copies stdin and stdout
// through it.
package connect

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// proxyAddr is the production relay address in the sandbox.
const proxyAddr = "127.0.0.1:3128"

const (
	usage            = "usage: masen __connect HOST PORT"
	handshakeTimeout = 30 * time.Second
	maxReason        = 200
)

// Main runs the role and returns the exit code. args is the full os.Args:
// args[1] is "__connect", args[2] is the host and args[3] is the port.
func Main(args []string) int {
	return run(args, os.Stdin, os.Stdout, os.Stderr, proxyAddr)
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, proxy string) int {
	if len(args) != 4 {
		fmt.Fprintln(stderr, "masen: "+usage)
		return 125
	}
	host, port := args[2], args[3]
	if err := checkTarget(host, port); err != nil {
		fmt.Fprintf(stderr, "masen: %v\n%s\n", err, usage)
		return 125
	}
	target := net.JoinHostPort(host, port)

	conn, err := net.DialTimeout("tcp", proxy, 10*time.Second)
	if err != nil {
		fmt.Fprintf(stderr, "masen: cannot reach the proxy: %s\n", escape(err.Error()))
		return 1
	}
	defer conn.Close()

	_ = conn.SetDeadline(time.Now().Add(handshakeTimeout))
	if _, err := fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target); err != nil {
		fmt.Fprintf(stderr, "masen: proxy: %s\n", escape(err.Error()))
		return 1
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil {
		fmt.Fprintf(stderr, "masen: bad answer from the proxy: %s\n", escape(err.Error()))
		return 1
	}
	if resp.StatusCode != http.StatusOK {
		reason, _ := bufio.NewReader(io.LimitReader(resp.Body, maxReason)).ReadString('\n')
		reason = strings.TrimSpace(reason)
		fmt.Fprintf(stderr, "masen: %s: %s\n", escape(resp.Status), escape(reason))
		return 1
	}
	_ = conn.SetDeadline(time.Time{})

	// br already holds the bytes that the server sent right after the 200.
	go func() {
		_, _ = io.Copy(conn, stdin)
		if tc, ok := conn.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
	}()
	if _, err := io.Copy(stdout, br); err != nil {
		fmt.Fprintf(stderr, "masen: tunnel: %s\n", escape(err.Error()))
		return 1
	}
	return 0
}

// checkTarget validates the host and port from the command line.
func checkTarget(host, port string) error {
	if host == "" {
		return fmt.Errorf("empty host")
	}
	for _, r := range host {
		if r <= ' ' || r == 0x7f {
			return fmt.Errorf("invalid host")
		}
	}
	// Atoi alone accepts a sign, so first check that all characters are digits.
	for _, c := range port {
		if c < '0' || c > '9' {
			return fmt.Errorf("invalid port")
		}
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("invalid port")
	}
	return nil
}

// escape replaces non-printable ASCII bytes with \xNN. It is a smaller copy of
// summary.Escape, because connect does not import summary.
func escape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c >= 0x7f {
			fmt.Fprintf(&b, `\x%02x`, c)
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}
