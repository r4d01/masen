package proxy

import (
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"sync"
	"time"

	"github.com/r4d01/masen/internal/spec"
)

// Proxy is the filtering proxy.
type Proxy struct {
	allow    spec.AllowList
	resolver Resolver
	rp       *httputil.ReverseProxy
	srv      *http.Server
	refusals refusals

	// filter decides whether a resolved address can be dialled for the matched
	// entry. Tests replace it to reach loopback test servers by name.
	filter func(netip.Addr, spec.AllowEntry) bool

	mu     sync.Mutex
	closed bool
	conns  map[net.Conn]struct{}
}

// New returns a proxy for the allowlist. It resolves names with r.
func New(allow spec.AllowList, r Resolver) *Proxy {
	p := &Proxy{allow: allow, resolver: r, filter: allowed, conns: map[net.Conn]struct{}{}}
	p.rp = newReverseProxy()
	p.srv = &http.Server{
		Handler:           p,
		ReadHeaderTimeout: 30 * time.Second,
		ErrorLog:          log.New(io.Discard, "", 0),
	}
	return p
}

// Serve serves proxy clients on l until Close. It returns http.ErrServerClosed
// after Close.
func (p *Proxy) Serve(l net.Listener) error { return p.srv.Serve(l) }

// Close stops the service and closes open tunnels.
func (p *Proxy) Close() error {
	err := p.srv.Close()
	p.mu.Lock()
	p.closed = true
	for c := range p.conns {
		c.Close()
	}
	p.mu.Unlock()
	return err
}

// Refused returns the recorded refusals (a maximum of 100 distinct) and the
// number of refusals beyond those.
func (p *Proxy) Refused() (list []Refusal, others int) { return p.refusals.get() }

func (p *Proxy) track(cs ...net.Conn) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return false
	}
	for _, c := range cs {
		p.conns[c] = struct{}{}
	}
	return true
}

func (p *Proxy) untrack(cs ...net.Conn) {
	p.mu.Lock()
	for _, c := range cs {
		delete(p.conns, c)
	}
	p.mu.Unlock()
}
