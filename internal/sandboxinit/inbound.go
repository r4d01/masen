package sandboxinit

import (
	"errors"
	"net"
	"strconv"
	"syscall"

	"github.com/r4d01/masen/internal/control"
	"github.com/r4d01/masen/internal/pipe"
)

// ServeInbound connects an inbound connection from the host to the program's
// port on the sandbox loopback: IPv4 first, IPv6 when IPv4 is refused. If both
// fail, the connection is closed.
func ServeInbound(in control.Inbound) {
	host, err := net.FileConn(in.Conn)
	in.Conn.Close()
	if err != nil {
		return
	}
	port := strconv.Itoa(int(in.Port))
	prog, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", port))
	if errors.Is(err, syscall.ECONNREFUSED) {
		prog, err = net.Dial("tcp", net.JoinHostPort("::1", port))
	}
	if err != nil {
		host.Close()
		return
	}
	pipe.Join(host, prog)
}
