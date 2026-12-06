package proxy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"

	"github.com/r4d01/masen/internal/spec"
)

type recResolver struct {
	mu    sync.Mutex
	calls []string
	addrs []netip.Addr
}

func (r *recResolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, host)
	return r.addrs, nil
}

func newTest(t *testing.T, res Resolver, allow ...string) *Proxy {
	t.Helper()
	var l spec.AllowList
	for _, s := range allow {
		l = append(l, entry(t, s))
	}
	return New(l, res)
}

func do(p *Proxy, method, target, host string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, nil)
	if method == http.MethodConnect {
		r.Host = host
	}
	w := httptest.NewRecorder()
	p.ServeHTTP(w, r)
	return w
}

func TestMethodPortRule(t *testing.T) {
	res := &recResolver{addrs: []netip.Addr{netip.MustParseAddr("10.0.0.1")}}
	p := newTest(t, res, "example.com", "other.example:8443")
	cases := []struct {
		method, target, host string
	}{
		{"CONNECT", "", "example.com:80"},
		{"GET", "http://example.com:443/", ""},
		{"GET", "http://example.com:8080/", ""},
		{"CONNECT", "", "other.example:443"},
		{"GET", "http://other.example/", ""},
	}
	for _, c := range cases {
		if w := do(p, c.method, c.target, c.host); w.Code != 403 {
			t.Errorf("%v: code %d, want 403", c, w.Code)
		}
	}
	if len(res.calls) != 0 {
		t.Errorf("resolver called for refused requests: %v", res.calls)
	}
}

func TestNeverResolvedWhenUnlisted(t *testing.T) {
	res := &recResolver{}
	p := newTest(t, res, "example.com")
	targets := []string{
		"http://evil.example/", "http://sub.example.com/", "http://example.com.evil/",
		"http://abcdef.tunnel.evil/", "https://example.com/", "/path",
	}
	for _, u := range targets {
		if w := do(p, "GET", u, ""); w.Code != 403 {
			t.Errorf("%s: code %d", u, w.Code)
		}
	}
	for _, h := range []string{"evil.example:443", "x.y:80", "example.com", "[::1]:443"} {
		if w := do(p, "CONNECT", "", h); w.Code != 403 {
			t.Errorf("CONNECT %s: code %d", h, w.Code)
		}
	}
	if len(res.calls) != 0 {
		t.Fatalf("resolver was called: %v", res.calls)
	}
}

func TestNameResolvingInternalIsRefused(t *testing.T) {
	res := &recResolver{addrs: []netip.Addr{netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("::ffff:10.0.0.1")}}
	p := newTest(t, res, "localhost:8080", "example.com")
	for _, c := range [][2]string{{"CONNECT", "localhost:8080"}, {"CONNECT", "example.com:443"}} {
		w := do(p, c[0], "", c[1])
		if w.Code != 403 || !strings.HasPrefix(w.Body.String(), "masen: ") {
			t.Errorf("%v: %d %q", c, w.Code, w.Body.String())
		}
	}
	list, _ := p.Refused()
	if len(list) != 2 {
		t.Fatalf("refusals: %+v", list)
	}
}

func TestRefusalCap(t *testing.T) {
	p := newTest(t, &recResolver{})
	for i := 0; i < 150; i++ {
		do(p, "GET", "http://h"+strings.Repeat("x", i)+".example/", "")
	}
	do(p, "GET", "http://hx.example/", "")
	list, others := p.Refused()
	if len(list) != 100 || others != 50 {
		t.Fatalf("len=%d others=%d", len(list), others)
	}
	if list[1].Count != 2 {
		t.Errorf("count = %d", list[1].Count)
	}
}
