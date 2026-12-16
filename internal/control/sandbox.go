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
	uc, err := unixConn(f)
	if err != nil {
		return nil, err
	}
	return &Sandbox{conn: uc}, nil
}

// NewSandboxFD is NewSandbox for an inherited descriptor number.
func NewSandboxFD(fd int) (*Sandbox, error) {
	return NewSandbox(os.NewFile(uintptr(fd), "control-sandbox"))
}

// Close closes the channel.
func (s *Sandbox) Close() error { return s.conn.Close() }

// SendConn creates a stream socketpair, sends one end to the host as a proxy
// connection and returns the other end.
func (s *Sandbox) SendConn() (net.Conn, error) { return s.send(msgConn) }

// SendIDE is SendConn for a VS Code connection.
func (s *Sandbox) SendIDE() (net.Conn, error) { return s.send(msgIDE) }

func (s *Sandbox) send(kind byte) (net.Conn, error) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("control: socketpair: %w", err)
	}
	_, _, err = s.conn.WriteMsgUnix([]byte{kind}, unix.UnixRights(fds[0]), nil)
	unix.Close(fds[0])
	if err != nil {
		unix.Close(fds[1])
		return nil, fmt.Errorf("control: send connection: %w", err)
	}
	f := os.NewFile(uintptr(fds[1]), "control-local")
	c, err := unixConn(f)
	if err != nil {
		return nil, err
	}
	return c, nil
}

// SendStarted tells the host that the sandbox setup has succeeded.
func (s *Sandbox) SendStarted() error {
	_, err := s.conn.Write([]byte{msgStarted})
	return err
}

// Recv waits for the next message from the host: a signal or an inbound
// connection. Descriptors arrive close-on-exec. It returns an error when the
// channel closes or sends something malformed.
func (s *Sandbox) Recv() (Message, error) {
	buf := make([]byte, readBuf)
	oob := make([]byte, unix.CmsgSpace(4))
	n, oobn, flags, _, err := s.conn.ReadMsgUnix(buf, oob)
	if err != nil {
		return Message{}, err
	}
	fds := parseFDs(oob[:oobn])
	if flags&(unix.MSG_CTRUNC|unix.MSG_TRUNC) != 0 {
		closeFDs(fds)
		return Message{}, errMalformed
	}
	msg, err := decodeSandbox(buf[:n], fds)
	if err != nil {
		closeFDs(fds)
	}
	return msg, err
}
