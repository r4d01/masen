package sandboxinit

import (
	"errors"
	"io"
	"net"

	"github.com/r4d01/masen/internal/control"
)

// Relay accepts connections on l and hands each one to the host through sb,
// copying both ways with half-close. It returns nil when l is closed.
func Relay(l net.Listener, sb *control.Sandbox) error {
	for {
		c, err := l.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		go relayConn(c, sb)
	}
}

type closeWriter interface{ CloseWrite() error }

func relayConn(c net.Conn, sb *control.Sandbox) {
	peer, err := sb.SendConn()
	if err != nil {
		c.Close()
		return
	}
	done := make(chan struct{}, 2)
	pipe := func(dst, src net.Conn) {
		// A copy error means one side went away. Unlike a proxy that closes
		// both ends on error, this half-closes dst and lets the other
		// direction finish on its own; relayConn closes both at the end.
		_, _ = io.Copy(dst, src)
		if cw, ok := dst.(closeWriter); ok {
			_ = cw.CloseWrite() // the peer may already be closed
		} else {
			dst.Close()
		}
		done <- struct{}{}
	}
	go pipe(peer, c)
	go pipe(c, peer)
	<-done
	<-done
	c.Close()
	peer.Close()
}
