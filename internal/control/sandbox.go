package control

import (
	"fmt"
	"net"
	"os"

	"golang.org/x/sys/unix"
)

// Sandbox is the sandbox side of the channel. `__init` uses it.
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
	return unixConn(f)
}

// SendStarted tells the host that the sandbox setup succeeded.
func (s *Sandbox) SendStarted() error {
	_, err := s.conn.Write([]byte{msgStarted})
	return err
}

// SendStopped tells the host that the program stopped.
func (s *Sandbox) SendStopped() error {
	_, err := s.conn.Write([]byte{msgStopped})
	return err
}

// Recv waits for the next message from the host: a signal or an inbound
// connection. Descriptors arrive as close-on-exec. It returns an error when the
// channel closes or when it receives a malformed message.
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
