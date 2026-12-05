// Package control is the channel between the host side of masen and the
// sandbox init process (`__init`).
//
// Wire format: the channel is a SOCK_SEQPACKET socketpair, and each message is
// exactly one packet. Byte 0 is the message type. Only the signal message has
// a payload, the signal number as 4 bytes in big-endian order.
//
//	msgConn    sandbox to host: 1 byte, carries exactly one descriptor (SCM_RIGHTS)
//	msgStarted sandbox to host: 1 byte, carries no descriptor
//	msgSignal  host to sandbox: 5 bytes, carries no descriptor
//
// Anything with a wrong length, an unknown type, a type sent in the wrong
// direction, or a wrong number of descriptors is malformed.
package control

import (
	"encoding/binary"
	"errors"

	"golang.org/x/sys/unix"
)

const (
	msgConn    byte = 1
	msgStarted byte = 2
	msgSignal  byte = 3

	signalLen = 5
	// readBuf is larger than any valid message so that an oversized packet is
	// seen as such (with MSG_TRUNC) instead of being cut to a valid length.
	readBuf = 16

	// MaxConns is the number of proxy connections that may be open at once.
	MaxConns = 256
)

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

// hostMsg is the kind of a validated packet received by the host side.
type hostMsg int

const (
	hostConn hostMsg = iota
	hostStarted
)

// classifyHost checks a packet received by the host side for its length, type
// and descriptor count.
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
	}
	return 0, errMalformed
}
