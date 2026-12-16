package ide

import (
	"context"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/r4d01/masen/internal/pipe"
)

const dialTimeout = 10 * time.Second

// Link connects connections from the sandbox to one host loopback port.
type Link struct {
	addr string
	// dial connects to addr; tests replace it.
	dial func(ctx context.Context, addr string) (net.Conn, error)
	ctx  context.Context
	stop context.CancelFunc

	mu     sync.Mutex
	closed bool
	conns  map[net.Conn]struct{}
	wg     sync.WaitGroup
}

// NewLink fixes the destination, 127.0.0.1:<port>, once.
func NewLink(port uint16) *Link {
	ctx, stop := context.WithCancel(context.Background())
	return &Link{
		addr:  net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port))),
		dial:  dialTCP,
		ctx:   ctx,
		stop:  stop,
		conns: make(map[net.Conn]struct{}),
	}
}

func dialTCP(ctx context.Context, addr string) (net.Conn, error) {
	d := net.Dialer{Timeout: dialTimeout}
	return d.DialContext(ctx, "tcp", addr)
}

// Serve dials the destination for each connection l accepts and copies both
// ways. It returns when l is closed. A failed dial closes the connection.
func (k *Link) Serve(l net.Listener) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		if !k.add(c) {
			c.Close()
			continue
		}
		k.wg.Add(1)
		go k.handle(c)
	}
}

func (k *Link) handle(c net.Conn) {
	defer k.wg.Done()
	defer k.remove(c)
	out, err := k.dial(k.ctx, k.addr)
	if err != nil {
		c.Close()
		return
	}
	if !k.add(out) {
		out.Close()
		c.Close()
		return
	}
	defer k.remove(out)
	pipe.Join(c, out)
}

// add registers c so Close can end it; it reports false after Close began.
func (k *Link) add(c net.Conn) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.closed {
		return false
	}
	k.conns[c] = struct{}{}
	return true
}

func (k *Link) remove(c net.Conn) {
	k.mu.Lock()
	delete(k.conns, c)
	k.mu.Unlock()
}

// Close cancels dials in progress, closes every open connection and waits for
// the goroutines.
func (k *Link) Close() {
	k.stop()
	k.mu.Lock()
	k.closed = true
	for c := range k.conns {
		c.Close()
	}
	k.mu.Unlock()
	k.wg.Wait()
}
