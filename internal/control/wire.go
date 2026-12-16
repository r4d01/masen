// Package control is the channel between the host side of masen and the
// sandbox init process (`__init`).
//
// Wire format: the channel is a SOCK_SEQPACKET socketpair, and each message is
// exactly one packet. Byte 0 is the message type. Only the signal message has
// a payload: the signal number as 4 bytes in big-endian order, or the
// sandbox port of an inbound connection as 2 bytes in big-endian order.
//
//	msgConn    sandbox to host: 1 byte, carries exactly one descriptor (SCM_RIGHTS)
//	msgStarted sandbox to host: 1 byte, carries no descriptor
//	msgSignal  host to sandbox: 5 bytes, carries no descriptor
//	msgInbound host to sandbox: 3 bytes, carries exactly one descriptor
//	msgIDE     sandbox to host: 1 byte, carries exactly one descriptor; malformed
//	           unless the host enabled VS Code connections
//
// Anything with a wrong length, an unknown type, a type sent in the wrong
// direction, or a wrong number of descriptors is malformed.
package control

import (
	"encoding/binary"
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

const (
	msgConn    byte = 1
	msgStarted byte = 2
	msgSignal  byte = 3
	msgInbound byte = 4
	msgIDE     byte = 5

	signalLen  = 5
	inboundLen = 3
	// readBuf is larger than any valid message so that an oversized packet is
	// seen as such (with MSG_TRUNC) instead of being cut to a valid length.
	readBuf = 16

	// MaxConns is the number of proxy and VS Code connections that may be open at once.
	MaxConns = 256
)

// Inbound is a connection from the host for the program's loopback port.
// Conn is one end of a stream socketpair; the receiver owns it.
type Inbound struct {
	Port uint16
	Conn *os.File
}

// Message is what the sandbox receives from the host: a signal (Signal is
// non-zero) or an inbound connection (Inbound is non-nil).
type Message struct {
	Signal  unix.Signal
	Inbound *Inbound
}

var errMalformed = errors.New("control: malformed message")

func encodeSignal(sig unix.Signal) []byte {
	b := make([]byte, signalLen)
	b[0] = msgSignal
	binary.BigEndian.PutUint32(b[1:], uint32(sig))
	return b
}

// decodeSignal checks a packet received by the sandbox side.
func decodeSignal(b []byte) (unix.Signal, error) {
	if len(b) != signalLen || b[0] != msgSignal {
		return 0, errMalformed
	}
	n := binary.BigEndian.Uint32(b[1:])
	if n == 0 || n > 64 {
		return 0, errMalformed
	}
	return unix.Signal(n), nil
}

func encodeInbound(port uint16) []byte {
	b := make([]byte, inboundLen)
	b[0] = msgInbound
	binary.BigEndian.PutUint16(b[1:], port)
	return b
}

// decodeInbound checks an inbound packet received by the sandbox side and
// returns its port.
func decodeInbound(b []byte) (uint16, error) {
	if len(b) != inboundLen || b[0] != msgInbound {
		return 0, errMalformed
	}
	port := binary.BigEndian.Uint16(b[1:])
	if port == 0 {
		return 0, errMalformed
	}
	return port, nil
}

// decodeSandbox checks a packet received by the sandbox side for its length,
// type and descriptor count. A signal carries no descriptor, an inbound
// message exactly one; fds are the received descriptors.
func decodeSandbox(b []byte, fds []int) (Message, error) {
	if len(b) > 0 && b[0] == msgInbound {
		port, err := decodeInbound(b)
		if err != nil || len(fds) != 1 {
			return Message{}, errMalformed
		}
		return Message{Inbound: &Inbound{Port: port, Conn: os.NewFile(uintptr(fds[0]), "control-inbound")}}, nil
	}
	sig, err := decodeSignal(b)
	if err != nil || len(fds) != 0 {
		return Message{}, errMalformed
	}
	return Message{Signal: sig}, nil
}

// hostMsg is the kind of a validated packet received by the host side.
type hostMsg int

const (
	hostConn hostMsg = iota
	hostStarted
	hostIDE
)

// classifyHost checks a packet received by the host side for its length, type
// and descriptor count. VS Code connections are valid only when ide is true.
func classifyHost(b []byte, nfds int, ide bool) (hostMsg, error) {
	if len(b) != 1 {
		return 0, errMalformed
	}
	switch b[0] {
	case msgConn:
		if nfds != 1 {
			return 0, errMalformed
		}
		return hostConn, nil
	case msgIDE:
		if nfds != 1 || !ide {
			return 0, errMalformed
		}
		return hostIDE, nil
	case msgStarted:
		if nfds != 0 {
			return 0, errMalformed
		}
		return hostStarted, nil
	}
	return 0, errMalformed
}
