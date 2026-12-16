package ide

import (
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

	mu     sync.Mutex
	closed bool
	conns  map[net.Conn]struct{}
	wg     sync.WaitGroup
}

// NewLink fixes the destination, 127.0.0.1:<port>, once.
func NewLink(port uint16) *Link {
	return &Link{
		addr:  net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port))),
		conns: make(map[net.Conn]struct{}),
	}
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
	d := net.Dialer{Timeout: dialTimeout}
	out, err := d.Dial("tcp", k.addr)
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

// Close closes every open connection and waits for the goroutines.
func (k *Link) Close() {
	k.mu.Lock()
	k.closed = true
	for c := range k.conns {
		c.Close()
	}
	k.mu.Unlock()
	k.wg.Wait()
}
