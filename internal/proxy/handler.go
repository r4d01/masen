package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/r4d01/masen/internal/spec"
)

const (
	dialTimeout    = 10 * time.Second
	resolveTimeout = 10 * time.Second
	maxHostLen     = 256
)

type checkedKey struct{}

// checkedFrom returns the value that ServeHTTP stored in ctx for the request.
func checkedFrom(ctx context.Context) (*checked, bool) {
	c, ok := ctx.Value(checkedKey{}).(*checked)
	return c, ok && c != nil
}

// checked is the result of the allowlist and address checks for a request.
type checked struct {
	host  string
	port  int
	addrs []netip.Addr
}

func clip(s string) string {
	if len(s) > maxHostLen {
		return s[:maxHostLen]
	}
	return s
}

// target returns the host and port that a request asks for. A non-empty reason
// means that the request is malformed or not supported and must be refused.
// host is then the part that could be read.
func target(r *http.Request) (host string, port int, reason string) {
	if r.Method == http.MethodConnect {
		h, ps, err := net.SplitHostPort(r.Host)
		if err != nil {
			return r.Host, 0, "CONNECT needs host:port"
		}
		port, ok := parsePort(ps)
		if !ok {
			return h, 0, "invalid port"
		}
		return h, port, ""
	}
	u := r.URL
	if u.Scheme != "http" || u.Host == "" {
		return r.Host, 0, "only absolute http:// requests and CONNECT are supported"
	}
	if ps := u.Port(); ps != "" {
		port, ok := parsePort(ps)
		if !ok {
			return u.Hostname(), 0, "invalid port"
		}
		return u.Hostname(), port, ""
	}
	return u.Hostname(), 80, ""
}

func parsePort(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 1 && n <= 65535
}

// refuse answers 403 and records the refusal.
func (p *Proxy) refuse(w http.ResponseWriter, method, host string, port int, reason string) {
	host = clip(host)
	p.refusals.add(clip(method), host, port, reason)
	http.Error(w, "masen: "+reason, http.StatusForbidden)
}

// ServeHTTP checks a request against the allowlist and the address filter. It
// then tunnels a CONNECT request or forwards a plain HTTP request. It records
// each refusal. It resolves no name before the allowlist passes.
func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host, port, reason := target(r)
	if reason != "" {
		p.refuse(w, r.Method, host, 0, reason)
		return
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")

	// The allowlist comes first: no name is resolved before this passes.
	entry, ok := p.match(r.Method, host, port)
	if !ok {
		p.refuse(w, r.Method, host, port, fmt.Sprintf("%s:%d is not allowed", strconv.Quote(clip(host)), port))
		return
	}

	addrs, err := p.addresses(r.Context(), host, entry)
	if err != nil {
		badGateway(w, err)
		return
	}
	if len(addrs) == 0 {
		p.refuse(w, r.Method, host, port, fmt.Sprintf("%s resolves only to refused addresses", strconv.Quote(clip(host))))
		return
	}
	c := &checked{host: host, port: port, addrs: addrs}
	if r.Method == http.MethodConnect {
		p.connect(w, r, c)
		return
	}
	p.rp.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), checkedKey{}, c)))
}

// match applies the allowlist and the method-port rule: an entry without a port
// permits plain HTTP to port 80 and CONNECT to port 443 only.
func (p *Proxy) match(method, host string, port int) (spec.AllowEntry, bool) {
	for _, e := range p.allow {
		if !e.Matches(host, port) {
			continue
		}
		if e.Port == 0 {
			if method == http.MethodConnect && port != 443 || method != http.MethodConnect && port != 80 {
				continue
			}
		}
		return e, true
	}
	return spec.AllowEntry{}, false
}

type resolveError struct{ host string }

func (e resolveError) Error() string { return "could not resolve " + strconv.Quote(clip(e.host)) }

// addresses returns the permitted addresses for host. It does not resolve IP
// literals.
func (p *Proxy) addresses(ctx context.Context, host string, e spec.AllowEntry) ([]netip.Addr, error) {
	var all []netip.Addr
	if a, err := netip.ParseAddr(host); err == nil {
		all = []netip.Addr{a}
	} else {
		ctx, cancel := context.WithTimeout(ctx, resolveTimeout)
		defer cancel()
		all, err = p.resolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return nil, resolveError{host}
		}
	}
	var out []netip.Addr
	for _, a := range all {
		if p.filter(a, e) {
			out = append(out, a.WithZone("").Unmap())
		}
	}
	return out, nil
}

func badGateway(w http.ResponseWriter, err error) {
	http.Error(w, "masen: "+err.Error(), http.StatusBadGateway)
}

// dial tries the checked addresses in order.
func dial(ctx context.Context, c *checked) (net.Conn, error) {
	d := net.Dialer{Timeout: dialTimeout}
	var last error
	for _, a := range c.addrs {
		conn, err := d.DialContext(ctx, "tcp", netip.AddrPortFrom(a, uint16(c.port)).String())
		if err == nil {
			return conn, nil
		}
		last = err
		if ctx.Err() != nil {
			break
		}
	}
	if last == nil {
		last = errors.New("no address")
	}
	return nil, last
}

type closeWriter interface{ CloseWrite() error }

func (p *Proxy) connect(w http.ResponseWriter, r *http.Request, c *checked) {
	up, err := dial(r.Context(), c)
	if err != nil {
		http.Error(w, "masen: could not connect to "+strconv.Quote(clip(c.host)), http.StatusBadGateway)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		up.Close()
		http.Error(w, "masen: cannot hijack", http.StatusInternalServerError)
		return
	}
	cl, rw, err := hj.Hijack()
	if err != nil {
		up.Close()
		return
	}
	if !p.track(cl, up) {
		cl.Close()
		up.Close()
		return
	}
	defer p.untrack(cl, up)
	defer cl.Close()
	defer up.Close()
	if _, err := io.WriteString(cl, "HTTP/1.1 200 Connection established\r\n\r\n"); err != nil {
		return
	}
	if n := rw.Reader.Buffered(); n > 0 {
		buf, _ := rw.Reader.Peek(n)
		if _, err := up.Write(buf); err != nil {
			return
		}
	}
	done := make(chan struct{}, 2)
	// Unlike the relay of the sandbox, a failed copy closes both ends. The
	// tunnel is tracked, and a half-open tunnel would keep the goroutine of the
	// other pipe and the connections until the peer gives up.
	pipe := func(dst, src net.Conn) {
		_, err := io.Copy(dst, src)
		if cw, ok := dst.(closeWriter); ok && err == nil {
			cw.CloseWrite()
		} else {
			dst.Close()
			src.Close()
		}
		done <- struct{}{}
	}
	go pipe(up, cl)
	go pipe(cl, up)
	<-done
	<-done
}

func newReverseProxy() *httputil.ReverseProxy {
	tr := &http.Transport{
		Proxy:             nil,
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			c, ok := checkedFrom(ctx)
			if !ok {
				return nil, errors.New("no checked address")
			}
			return dial(ctx, c)
		},
	}
	return &httputil.ReverseProxy{
		Transport:     tr,
		FlushInterval: -1,
		Rewrite: func(pr *httputil.ProxyRequest) {
			c, ok := checkedFrom(pr.In.Context())
			if !ok {
				// Without a host, the transport fails the request.
				pr.Out.URL.Host = ""
				return
			}
			h := c.host
			if strings.Contains(h, ":") {
				h = "[" + h + "]"
			}
			if c.port != 80 {
				h += ":" + strconv.Itoa(c.port)
			}
			pr.Out.URL.Scheme = "http"
			pr.Out.URL.Host = h
			pr.Out.URL.User = nil
			pr.Out.Host = h
			for k := range pr.Out.Header {
				if strings.HasPrefix(strings.ToLower(k), "proxy-") {
					delete(pr.Out.Header, k)
				}
			}
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			http.Error(w, "masen: upstream request failed", http.StatusBadGateway)
		},
	}
}
