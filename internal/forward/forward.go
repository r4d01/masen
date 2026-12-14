// Package forward opens the exposed ports on the host and hands each inbound
// connection to a send function. It knows nothing of bubblewrap or of the wire
// format that carries the connection into the sandbox.
package forward

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"strconv"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/unix"

	"github.com/r4d01/masen/internal/spec"
)

// MaxOpen is the number of connections open at once, over all ports. It bounds
// the host's descriptors and goroutines.
const MaxOpen = 256

type listener struct {
	net.Listener
	port spec.Port
}

// Forwarder serves the exposed ports.
type Forwarder struct {
	listeners []listener
	slots     chan struct{}
	dropped   atomic.Int64
	wg        sync.WaitGroup

	mu     sync.Mutex
	closed bool
	conns  map[net.Conn]struct{}
}

// Listen opens every port on the host, in order. If one fails, the ones
// already open are closed and the error for the first failing entry is
// returned.
func Listen(ports []spec.Port) (*Forwarder, error) {
	f := &Forwarder{
		slots: make(chan struct{}, MaxOpen),
		conns: make(map[net.Conn]struct{}),
	}
	for _, p := range ports {
		l, err := net.Listen("tcp", netip.AddrPortFrom(p.Addr, p.HostPort).String())
		if err != nil {
			for _, o := range f.listeners {
				o.Close()
			}
			return nil, listenError(p, err)
		}
		f.listeners = append(f.listeners, listener{l, p})
	}
	return f, nil
}

func listenError(p spec.Port, err error) error {
	addr := netip.AddrPortFrom(p.Addr, p.HostPort).String()
	text := err.Error()
	var errno unix.Errno
	if errors.As(err, &errno) {
		text = errno.Error()
	}
	prefix := fmt.Sprintf("port %q: cannot open %s on the host: %s", p.Entry, addr, text)
	sandbox := strconv.Itoa(int(p.SandboxPort))
	switch {
	case errors.Is(err, unix.EADDRINUSE):
		return fmt.Errorf("%s; stop the program using it or choose another host port with HOSTPORT:%s", prefix, sandbox)
	case errors.Is(err, unix.EADDRNOTAVAIL):
		return fmt.Errorf("%s; use an address this host has, or 0.0.0.0", prefix)
	case errors.Is(err, unix.EACCES):
		return fmt.Errorf("%s; choose a host port from 1024 up, for example %s:%s", prefix, sandbox, sandbox)
	}
	return errors.New(prefix)
}

// Serve starts accepting in the background and returns at once. send gets the
// sandbox port and one end of a socketpair and must not keep the file: Serve
// closes it when send returns.
func (f *Forwarder) Serve(send func(port uint16, conn *os.File) error) {
	for _, l := range f.listeners {
		f.wg.Add(1)
		go f.accept(l, send)
	}
}

func (f *Forwarder) accept(l listener, send func(uint16, *os.File) error) {
	defer f.wg.Done()
	for {
		conn, err := l.Accept()
		if err != nil {
			return // closed
		}
		select {
		case f.slots <- struct{}{}:
		default:
			conn.Close()
			f.dropped.Add(1)
			continue
		}
		f.wg.Add(1)
		go func() {
			defer f.wg.Done()
			defer func() { <-f.slots }()
			f.handle(conn, l.port.SandboxPort, send)
		}()
	}
}

func (f *Forwarder) handle(conn net.Conn, port uint16, send func(uint16, *os.File) error) {
	defer conn.Close()
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return
	}
	ours := os.NewFile(uintptr(fds[0]), "forward")
	theirs := os.NewFile(uintptr(fds[1]), "forward")
	defer ours.Close()
	err = send(port, theirs)
	theirs.Close()
	if err != nil {
		return
	}
	local, err := net.FileConn(ours)
	if err != nil {
		return
	}
	defer local.Close()
	if !f.track(conn, local) {
		return
	}
	defer f.untrack(conn, local)
	join(conn, local)
}

// track registers the connections so Close can end them. It reports false if
// Close has already begun.
func (f *Forwarder) track(a, b net.Conn) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return false
	}
	f.conns[a] = struct{}{}
	f.conns[b] = struct{}{}
	return true
}

func (f *Forwarder) untrack(a, b net.Conn) {
	f.mu.Lock()
	delete(f.conns, a)
	delete(f.conns, b)
	f.mu.Unlock()
}

// Close closes the listeners and every open connection, and waits for all
// goroutines.
func (f *Forwarder) Close() error {
	var first error
	for _, l := range f.listeners {
		if err := l.Close(); err != nil && first == nil {
			first = err
		}
	}
	f.mu.Lock()
	f.closed = true
	for c := range f.conns {
		if err := c.Close(); err != nil && first == nil {
			first = err
		}
	}
	f.mu.Unlock()
	f.wg.Wait()
	return first
}

// Dropped is the number of connections closed at once because MaxOpen were
// already open.
func (f *Forwarder) Dropped() int { return int(f.dropped.Load()) }

type closeWriter interface{ CloseWrite() error }

// join copies both ways until both directions end, passing a half-close on,
// then closes both.
func join(a, b net.Conn) {
	done := make(chan struct{}, 2)
	pipe := func(dst, src net.Conn) {
		_, _ = io.Copy(dst, src)
		if cw, ok := dst.(closeWriter); ok {
			_ = cw.CloseWrite() // the peer may already be closed
		} else {
			dst.Close()
		}
		done <- struct{}{}
	}
	go pipe(a, b)
	go pipe(b, a)
	<-done
	<-done
	a.Close()
	b.Close()
}
