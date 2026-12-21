// Package pipe joins two connections.
package pipe

import (
	"io"
	"net"
)

type closeWriter interface{ CloseWrite() error }

// Join copies in both directions between a and b until both directions end. It
// passes on a half-close. It then closes both.
func Join(a, b net.Conn) {
	done := make(chan struct{}, 2)
	copyOne := func(dst, src net.Conn) {
		// A copy error means that one side went away. A proxy closes both ends
		// on an error. Join does not: it half-closes dst and lets the other
		// direction finish on its own. Join closes both at the end.
		_, _ = io.Copy(dst, src)
		if cw, ok := dst.(closeWriter); ok {
			_ = cw.CloseWrite() // the peer can already be closed
		} else {
			dst.Close()
		}
		done <- struct{}{}
	}
	go copyOne(a, b)
	go copyOne(b, a)
	<-done
	<-done
	a.Close()
	b.Close()
}
