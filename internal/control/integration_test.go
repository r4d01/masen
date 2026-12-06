//go:build integration

package control

import (
	"io"
	"net"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

type rig struct {
	l   *Listener
	s   *Sandbox
	raw int // raw sandbox-side descriptor for hostile messages
}

func newRig(t *testing.T) *rig {
	t.Helper()
	h, s, err := Pair()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := unix.Dup(int(s.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	l, err := NewListener(h)
	if err != nil {
		t.Fatal(err)
	}
	sb, err := NewSandbox(s)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close(); sb.Close(); unix.Close(raw) })
	return &rig{l, sb, raw}
}

func (r *rig) sendRaw(t *testing.T, msg []byte, fds ...int) {
	t.Helper()
	var oob []byte
	if len(fds) > 0 {
		oob = unix.UnixRights(fds...)
	}
	if err := unix.Sendmsg(r.raw, msg, oob, nil, 0); err != nil {
		t.Fatal(err)
	}
}

func waitClosed(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatalf("timeout waiting for %s", what)
	}
}

func notClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return false
	case <-time.After(100 * time.Millisecond):
		return true
	}
}

func accept(t *testing.T, l *Listener) net.Conn {
	t.Helper()
	type res struct {
		c   net.Conn
		err error
	}
	ch := make(chan res, 1)
	go func() { c, err := l.Accept(); ch <- res{c, err} }()
	select {
	case r := <-ch:
		if r.err != nil {
			t.Fatal(r.err)
		}
		return r.c
	case <-time.After(5 * time.Second):
		t.Fatal("timeout in Accept")
	}
	return nil
}

func TestStarted(t *testing.T) {
	r := newRig(t)
	if !notClosed(r.l.Started()) {
		t.Fatal("started before it was sent")
	}
	if err := r.s.SendStarted(); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, r.l.Started(), "started")
	// A second started is malformed and closes the channel.
	if err := r.s.SendStarted(); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, r.l.Done(), "done")
}

func TestPassConnBothWays(t *testing.T) {
	r := newRig(t)
	local, err := r.s.SendConn()
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()
	remote := accept(t, r.l)
	defer remote.Close()

	if _, err := local.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(remote, buf); err != nil || string(buf) != "ping" {
		t.Fatalf("got %q, %v", buf, err)
	}
	if _, err := remote.Write([]byte("pong")); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(local, buf); err != nil || string(buf) != "pong" {
		t.Fatalf("got %q, %v", buf, err)
	}
}

func TestReceivedDescriptorIsCloexec(t *testing.T) {
	r := newRig(t)
	// Inspect the descriptor before the listener wraps it: read from a
	// second pair using the same flags the listener uses.
	h, s, err := Pair()
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	defer s.Close()
	fds, _ := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	defer unix.Close(fds[0])
	defer unix.Close(fds[1])
	if err := unix.Sendmsg(int(s.Fd()), []byte{msgConn}, unix.UnixRights(fds[0]), nil, 0); err != nil {
		t.Fatal(err)
	}
	uc, _ := net.FileConn(h)
	buf, oob := make([]byte, 8), make([]byte, unix.CmsgSpace(4))
	_, oobn, _, _, err := uc.(*net.UnixConn).ReadMsgUnix(buf, oob)
	if err != nil {
		t.Fatal(err)
	}
	got := parseFDs(oob[:oobn])
	if len(got) != 1 {
		t.Fatalf("got %d fds", len(got))
	}
	defer unix.Close(got[0])
	fl, _ := unix.FcntlInt(uintptr(got[0]), unix.F_GETFD, 0)
	if fl&unix.FD_CLOEXEC == 0 {
		t.Fatal("received descriptor is not close-on-exec")
	}
	_ = r
}

func TestInvalidDescriptorsRefused(t *testing.T) {
	r := newRig(t)

	file, err := os.Open("/dev/null")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	dgram, err := unix.Socket(unix.AF_UNIX, unix.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(dgram)
	inet, err := unix.Socket(unix.AF_INET, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(inet)
	seq, err := unix.Socket(unix.AF_UNIX, unix.SOCK_SEQPACKET, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(seq)

	for _, fd := range []int{int(file.Fd()), dgram, inet, seq} {
		r.sendRaw(t, []byte{msgConn}, fd)
	}
	// A valid one afterwards shows the channel stayed open.
	c, err := r.s.SendConn()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	accept(t, r.l).Close()
	if got := r.l.Refused(); got != 4 {
		t.Fatalf("refused = %d, want 4", got)
	}
}

func TestTwoDescriptorsCloseChannel(t *testing.T) {
	r := newRig(t)
	a, _ := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	b, _ := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	defer unix.Close(a)
	defer unix.Close(b)
	r.sendRaw(t, []byte{msgConn}, a, b)
	waitClosed(t, r.l.Done(), "done")
}

func TestCtruncClosesChannel(t *testing.T) {
	r := newRig(t)
	// Three descriptors do not fit the one-descriptor control buffer.
	var fds []int
	for i := 0; i < 3; i++ {
		fd, _ := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM, 0)
		defer unix.Close(fd)
		fds = append(fds, fd)
	}
	r.sendRaw(t, []byte{msgConn}, fds...)
	waitClosed(t, r.l.Done(), "done")
}

func TestOversizedPacketClosesChannel(t *testing.T) {
	r := newRig(t)
	r.sendRaw(t, make([]byte, 4096))
	waitClosed(t, r.l.Done(), "done")
}

func TestMalformedClosesChannel(t *testing.T) {
	a, _ := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	defer unix.Close(a)
	tests := map[string]struct {
		msg []byte
		fds []int
	}{
		"unknown type":    {[]byte{99}, nil},
		"empty packet":    {[]byte{}, nil},
		"conn without fd": {[]byte{msgConn}, nil},
		"conn long":       {[]byte{msgConn, 1}, []int{a}},
		"started with fd": {[]byte{msgStarted}, []int{a}},
		"signal to host":  {encodeSignal(unix.SIGINT), nil},
		"type zero":       {[]byte{0}, nil},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.sendRaw(t, tt.msg, tt.fds...)
			waitClosed(t, r.l.Done(), "done")
			if _, err := r.l.Accept(); err == nil {
				t.Fatal("Accept succeeded on a closed channel")
			}
		})
	}
}

func TestConnectionCap(t *testing.T) {
	r := newRig(t)
	var locals []net.Conn
	defer func() {
		for _, c := range locals {
			c.Close()
		}
	}()
	for i := 0; i < MaxConns; i++ {
		c, err := r.s.SendConn()
		if err != nil {
			t.Fatal(err)
		}
		locals = append(locals, c)
	}
	// Over the cap: closed at once and counted.
	extra, err := r.s.SendConn()
	if err != nil {
		t.Fatal(err)
	}
	defer extra.Close()
	extra.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := extra.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("extra connection read: %v, want EOF", err)
	}
	if got := r.l.Refused(); got != 1 {
		t.Fatalf("refused = %d, want 1", got)
	}

	// Accept them all; closing one frees a slot.
	var accepted []net.Conn
	for i := 0; i < MaxConns; i++ {
		accepted = append(accepted, accept(t, r.l))
	}
	accepted[0].Close()
	accepted[0].Close() // a second Close must free no second slot
	one, err := r.s.SendConn()
	if err != nil {
		t.Fatal(err)
	}
	defer one.Close()
	accept(t, r.l) // takes the one free slot
	two, err := r.s.SendConn()
	if err != nil {
		t.Fatal(err)
	}
	defer two.Close()
	two.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := two.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("connection over the cap read: %v, want EOF", err)
	}
	if got := r.l.Refused(); got != 2 {
		t.Fatalf("refused = %d, want 2", got)
	}
	for _, c := range accepted {
		c.Close()
	}
}

func TestSignals(t *testing.T) {
	r := newRig(t)
	for _, sig := range []unix.Signal{unix.SIGINT, unix.SIGTERM, unix.SIGHUP, unix.SIGQUIT} {
		if err := r.l.SendSignal(sig); err != nil {
			t.Fatal(err)
		}
		got, err := r.s.RecvSignal()
		if err != nil || got != sig {
			t.Fatalf("got %v, %v; want %v", got, err, sig)
		}
	}
}

func TestRecvSignalErrorsWhenChannelCloses(t *testing.T) {
	r := newRig(t)
	errc := make(chan error, 1)
	go func() { _, err := r.s.RecvSignal(); errc <- err }()
	r.l.Close()
	select {
	case err := <-errc:
		if err == nil {
			t.Fatal("expected error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RecvSignal did not return")
	}
}

func TestRecvSignalMalformed(t *testing.T) {
	h, s, err := Pair()
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	sb, err := NewSandbox(s)
	if err != nil {
		t.Fatal(err)
	}
	defer sb.Close()
	if err := unix.Sendmsg(int(h.Fd()), []byte{msgSignal, 1}, nil, nil, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := sb.RecvSignal(); err == nil {
		t.Fatal("malformed signal accepted")
	}
}

func TestAcceptAfterClose(t *testing.T) {
	r := newRig(t)
	r.l.Close()
	if _, err := r.l.Accept(); err == nil {
		t.Fatal("Accept after Close succeeded")
	}
}
