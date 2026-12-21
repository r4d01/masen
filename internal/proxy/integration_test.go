//go:build integration

package proxy

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/r4d01/masen/internal/spec"
)

type seqResolver struct {
	mu   sync.Mutex
	n    int
	seqs [][]netip.Addr
}

func (r *seqResolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.n
	if i >= len(r.seqs) {
		i = len(r.seqs) - 1
	}
	r.n++
	return r.seqs[i], nil
}

func startProxy(t *testing.T, res Resolver, hook bool, allow ...string) (*Proxy, string) {
	t.Helper()
	var l spec.AllowList
	for _, s := range allow {
		l = append(l, entry(t, s))
	}
	p := New(l, res)
	if hook {
		p.filter = func(netip.Addr, spec.AllowEntry) bool { return true }
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go p.Serve(ln)
	t.Cleanup(func() { p.Close() })
	return p, ln.Addr().String()
}

func echoHostServer(t *testing.T) (*httptest.Server, *string) {
	var mu sync.Mutex
	var host string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		host = r.Host
		mu.Unlock()
		fmt.Fprintf(w, "host=%s proxyhdr=%q", r.Host, r.Header.Get("Proxy-Authorization"))
	}))
	t.Cleanup(s.Close)
	return s, &host
}

func rawRequest(t *testing.T, proxyAddr, req string) (string, string) {
	t.Helper()
	c, err := net.Dial("tcp", proxyAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	io.WriteString(c, req)
	resp, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	return resp.Status, string(b)
}

func TestPlainHTTPHostIsChecked(t *testing.T) {
	s, _ := echoHostServer(t)
	addr := s.Listener.Addr().String()
	_, pa := startProxy(t, &recResolver{}, false, addr)
	status, body := rawRequest(t, pa, "GET http://"+addr+"/x HTTP/1.1\r\nHost: evil.example\r\nProxy-Authorization: secret\r\nConnection: close\r\n\r\n")
	if !strings.HasPrefix(status, "200") {
		t.Fatalf("status %s body %s", status, body)
	}
	if want := "host=" + addr + ` proxyhdr=""`; body != want {
		t.Fatalf("body %q, want %q", body, want)
	}
}

func TestPlainHTTPByNameWithHook(t *testing.T) {
	s, _ := echoHostServer(t)
	_, port, _ := net.SplitHostPort(s.Listener.Addr().String())
	res := &recResolver{addrs: []netip.Addr{netip.MustParseAddr("127.0.0.1")}}
	_, pa := startProxy(t, res, true, "site.example:"+port)
	status, body := rawRequest(t, pa, "GET http://site.example:"+port+"/ HTTP/1.1\r\nHost: other\r\nConnection: close\r\n\r\n")
	if !strings.HasPrefix(status, "200") || !strings.Contains(body, "host=site.example:"+port) {
		t.Fatalf("%s %s", status, body)
	}
}

func TestConnectEcho(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				io.Copy(c, c)
				c.Close()
			}()
		}
	}()
	addr := ln.Addr().String()
	_, pa := startProxy(t, &recResolver{}, false, addr)
	c, err := net.Dial("tcp", pa)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	// Send the tunnel data in the same write as the request to test buffered
	// bytes.
	io.WriteString(c, "CONNECT "+addr+" HTTP/1.1\r\nHost: "+addr+"\r\n\r\nhello")
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, nil)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("%v %v", resp, err)
	}
	buf := make([]byte, 5)
	if _, err := io.ReadFull(br, buf); err != nil || string(buf) != "hello" {
		t.Fatalf("%q %v", buf, err)
	}
	// Half-close: the echo server sees EOF and closes, so the test reads EOF.
	c.(*net.TCPConn).CloseWrite()
	if _, err := br.ReadByte(); err != io.EOF {
		t.Fatalf("want EOF, got %v", err)
	}
}

func TestRefusals(t *testing.T) {
	s, _ := echoHostServer(t)
	addr := s.Listener.Addr().String()
	p, pa := startProxy(t, &recResolver{}, false, addr, "127.0.0.1:1", "intranet.example:8080")
	for _, req := range []string{
		"GET http://127.0.0.1:2/ HTTP/1.1\r\nHost: x\r\n\r\n",   // not listed
		"CONNECT 127.0.0.1:99999 HTTP/1.1\r\nHost: x\r\n\r\n",   // bad port
		"GET /origin HTTP/1.1\r\nHost: " + addr + "\r\n\r\n",    // origin form
		"GET https://" + addr + "/ HTTP/1.1\r\nHost: x\r\n\r\n", // https URL
		"GET ftp://" + addr + "/ HTTP/1.1\r\nHost: x\r\n\r\n",   // other scheme
	} {
		status, body := rawRequest(t, pa, req)
		if !strings.HasPrefix(status, "403") || !strings.HasPrefix(body, "masen: ") || strings.Count(body, "\n") != 1 {
			t.Errorf("%q: %s %q", req, status, body)
		}
	}
	// Allowed by an IP-literal entry for a loopback address: it passes the
	// filter, then the dial fails (nothing listens there). The result is 502,
	// not 403.
	status, _ := rawRequest(t, pa, "CONNECT 127.0.0.1:1 HTTP/1.1\r\nHost: x\r\n\r\n")
	if strings.HasPrefix(status, "403") {
		t.Errorf("literal entry should lift filter, got %s", status)
	}
	// A name entry never does.
	status, _ = rawRequest(t, pa, "CONNECT intranet.example:8080 HTTP/1.1\r\nHost: x\r\n\r\n")
	if !strings.HasPrefix(status, "403") {
		t.Errorf("name entry: %s", status)
	}
	if list, _ := p.Refused(); len(list) == 0 {
		t.Error("no refusals recorded")
	}
}

func TestRebinding(t *testing.T) {
	s, _ := echoHostServer(t)
	_, port, _ := net.SplitHostPort(s.Listener.Addr().String())
	res := &seqResolver{seqs: [][]netip.Addr{
		{netip.MustParseAddr("127.0.0.1")}, // first lookup
		{netip.MustParseAddr("127.0.0.1")},
	}}
	// With the real filter, a name that resolves to loopback is refused
	// immediately.
	_, pa := startProxy(t, res, false, "rebind.example:"+port)
	status, _ := rawRequest(t, pa, "GET http://rebind.example:"+port+"/ HTTP/1.1\r\nHost: x\r\n\r\n")
	if !strings.HasPrefix(status, "403") {
		t.Fatalf("status %s", status)
	}

	// Rebinding: the first answer is allowed (a test hook permits loopback only
	// for the first answer) and later answers point elsewhere. The dial must
	// use the first, checked address. The resolver is asked once for each
	// request.
	res2 := &seqResolver{seqs: [][]netip.Addr{
		{netip.MustParseAddr("127.0.0.1")},
		{netip.MustParseAddr("10.255.255.1")},
	}}
	p2, pa2 := startProxy(t, res2, true, "rebind.example:"+port)
	_ = p2
	status, body := rawRequest(t, pa2, "GET http://rebind.example:"+port+"/ HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n")
	if !strings.HasPrefix(status, "200") {
		t.Fatalf("%s %s", status, body)
	}
	if res2.n != 1 {
		t.Errorf("resolver called %d times, want 1", res2.n)
	}
}
