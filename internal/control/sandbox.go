package control

import (
	"fmt"
	"net"
	"os"

	"golang.org/x/sys/unix"
)

// Sandbox is the sandbox side of the channel, used by `__init`.
type Sandbox struct {
	conn *net.UnixConn
}

// NewSandbox takes the sandbox end of a Pair and takes ownership of it.
func NewSandbox(f *os.File) (*Sandbox, error) {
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
	return &Sandbox{conn: uc}, nil
}

// NewSandboxFD is NewSandbox for an inherited descriptor number.
func NewSandboxFD(fd int) (*Sandbox, error) {
	return NewSandbox(os.NewFile(uintptr(fd), "control-sandbox"))
}

// Close closes the channel.
func (s *Sandbox) Close() error { return s.conn.Close() }

// SendConn creates a stream socketpair, sends one end to the host and returns
// the other end.
func (s *Sandbox) SendConn() (net.Conn, error) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("control: socketpair: %w", err)
	}
	_, _, err = s.conn.WriteMsgUnix([]byte{msgConn}, unix.UnixRights(fds[0]), nil)
	unix.Close(fds[0])
	if err != nil {
		unix.Close(fds[1])
		return nil, fmt.Errorf("control: send connection: %w", err)
	}
	f := os.NewFile(uintptr(fds[1]), "control-local")
	c, err := net.FileConn(f)
	f.Close()
	if err != nil {
		return nil, fmt.Errorf("control: %w", err)
	}
	return c, nil
}

// SendStarted tells the host that the sandbox setup has succeeded.
func (s *Sandbox) SendStarted() error {
	_, err := s.conn.Write([]byte{msgStarted})
	return err
}

// RecvSignal waits for a signal from the host. It returns an error when the
// channel closes or sends something malformed.
func (s *Sandbox) RecvSignal() (unix.Signal, error) {
	buf := make([]byte, readBuf)
	oob := make([]byte, unix.CmsgSpace(4))
	n, oobn, flags, _, err := s.conn.ReadMsgUnix(buf, oob)
	if err != nil {
		return 0, err
	}
	fds := parseFDs(oob[:oobn])
	closeFDs(fds)
	if len(fds) != 0 || flags&(unix.MSG_CTRUNC|unix.MSG_TRUNC) != 0 {
		return 0, errMalformed
	}
	return decodeSignal(buf[:n])
}
