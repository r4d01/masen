package control

import (
	"fmt"
	"net"
	"os"
)

// unixConn turns f into a *net.UnixConn and closes f. It fails when f is not
// a unix socket.
func unixConn(f *os.File) (*net.UnixConn, error) {
	c, err := net.FileConn(f)
	f.Close()
	if err != nil {
		return nil, fmt.Errorf("control: %w", err)
	}
	uc, ok := c.(*net.UnixConn)
	if !ok {
		c.Close()
		return nil, fmt.Errorf("control: not a unix socket")
	}
	return uc, nil
}
