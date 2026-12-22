// Package control is the channel between the host side of masen and the sandbox
// init process (`__init`).
//
// Wire format: the channel is a SOCK_SEQPACKET socketpair. Each message is one
// packet. Byte 0 is the message type. Two messages have a payload in big-endian
// order: msgSignal carries the signal number (4 bytes) and msgInbound carries
// the sandbox port of the inbound connection (2 bytes).
//
//	msgConn    sandbox to host: 1 byte, carries exactly one descriptor (SCM_RIGHTS)
//	msgStarted sandbox to host: 1 byte, carries no descriptor
//	msgStopped sandbox to host: 1 byte, carries no descriptor
//	msgSignal  host to sandbox: 5 bytes, carries no descriptor
//	msgInbound host to sandbox: 3 bytes, carries exactly one descriptor
//
// A message is malformed if it has a wrong length, an unknown type, a type for
// the wrong direction, or a wrong number of descriptors.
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
	msgStopped byte = 5

	signalLen  = 5
	inboundLen = 3
	// readBuf is larger than any valid message. An oversized packet is then
	// seen as oversized (with MSG_TRUNC) and is not cut to a valid length.
	readBuf = 16

	// MaxConns is the maximum number of proxy connections that can be open at
	// the same time.
	MaxConns = 256
)

// Inbound is a connection from the host for the loopback port of the program.
// Conn is one end of a stream socketpair. The receiver owns it.
type Inbound struct {
	Port uint16
	Conn *os.File
}

// Message is what the sandbox receives from the host: a signal (Signal is not
// zero) or an inbound connection (Inbound is not nil).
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

// decodeSignal checks a packet that the sandbox side received.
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

// decodeInbound checks an inbound packet that the sandbox side received and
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

// decodeSandbox checks the length, type and descriptor count of a packet that
// the sandbox side received. A signal carries no descriptor. An inbound message
// carries exactly one. fds are the received descriptors.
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

// hostMsg is the kind of a validated packet that the host side received.
type hostMsg int

const (
	hostConn hostMsg = iota
	hostStarted
	hostStopped
)

// classifyHost checks the length, type and descriptor count of a packet that
// the host side received.
func classifyHost(b []byte, nfds int) (hostMsg, error) {
	if len(b) != 1 {
		return 0, errMalformed
	}
	switch b[0] {
	case msgConn:
		if nfds != 1 {
			return 0, errMalformed
		}
		return hostConn, nil
	case msgStarted:
		if nfds != 0 {
			return 0, errMalformed
		}
		return hostStarted, nil
	case msgStopped:
		if nfds != 0 {
			return 0, errMalformed
		}
		return hostStopped, nil
	}
	return 0, errMalformed
}
