package sandboxinit

import (
	"errors"
	"net"

	"github.com/r4d01/masen/internal/pipe"
)

// Relay accepts connections on l and hands each one to the host through send
// (the control channel's SendConn or SendIDE), copying both ways with
// half-close. It returns nil when l is closed.
func Relay(l net.Listener, send func() (net.Conn, error)) error {
	for {
		c, err := l.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		go relayConn(c, send)
	}
}

func relayConn(c net.Conn, send func() (net.Conn, error)) {
	peer, err := send()
	if err != nil {
		c.Close()
		return
	}
	pipe.Join(c, peer)
}
