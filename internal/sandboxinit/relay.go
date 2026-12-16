package sandboxinit

import (
	"errors"
	"net"

	"github.com/r4d01/masen/internal/control"
	"github.com/r4d01/masen/internal/pipe"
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

func relayConn(c net.Conn, sb *control.Sandbox) {
	peer, err := sb.SendConn()
	if err != nil {
		c.Close()
		return
	}
	pipe.Join(c, peer)
}
