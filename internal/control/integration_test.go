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
	// A second started message is malformed and closes the channel.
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
	// Examine the descriptor before the listener wraps it. Read from a second
	// pair with the same flags as the listener.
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
	// A valid message afterwards shows that the channel stayed open.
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
	// Three descriptors do not fit in the control buffer for one descriptor.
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
		"stopped with fd": {[]byte{msgStopped}, []int{a}},
		"stopped long":    {[]byte{msgStopped, 1}, nil},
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
	// Over the cap: the connection is closed immediately and counted.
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

	// Accept them all. A close of one frees a slot.
	var accepted []net.Conn
	for i := 0; i < MaxConns; i++ {
		accepted = append(accepted, accept(t, r.l))
	}
	accepted[0].Close()
	accepted[0].Close() // a second Close must not free a second slot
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
		got, err := r.s.Recv()
		if err != nil || got.Signal != sig || got.Inbound != nil {
			t.Fatalf("got %v, %v; want %v", got, err, sig)
		}
	}
}

func TestRecvErrorsWhenChannelCloses(t *testing.T) {
	r := newRig(t)
	errc := make(chan error, 1)
	go func() { _, err := r.s.Recv(); errc <- err }()
	r.l.Close()
	select {
	case err := <-errc:
		if err == nil {
			t.Fatal("expected error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Recv did not return")
	}
}

func TestRecvMalformed(t *testing.T) {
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
	if _, err := sb.Recv(); err == nil {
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

func TestInboundFromSeveralGoroutines(t *testing.T) {
	r := newRig(t)
	const n = 20
	for i := 0; i < n; i++ {
		go func(i int) {
			a, b, err := socketPair()
			if err != nil {
				t.Error(err)
				return
			}
			defer a.Close()
			defer b.Close()
			if _, err := a.Write([]byte{byte(i)}); err != nil {
				t.Error(err)
			}
			if err := r.l.SendInbound(Inbound{Port: uint16(1000 + i), Conn: b}); err != nil {
				t.Error(err)
			}
		}(i)
	}
	seen := map[uint16]bool{}
	for i := 0; i < n; i++ {
		msg, err := r.s.Recv()
		if err != nil || msg.Inbound == nil {
			t.Fatalf("got %v, %v", msg, err)
		}
		in := msg.Inbound
		flags, err := unix.FcntlInt(in.Conn.Fd(), unix.F_GETFD, 0)
		if err != nil || flags&unix.FD_CLOEXEC == 0 {
			t.Errorf("descriptor not close-on-exec: %v, %v", flags, err)
		}
		buf := make([]byte, 1)
		if _, err := io.ReadFull(in.Conn, buf); err != nil {
			t.Fatal(err)
		}
		if uint16(1000+int(buf[0])) != in.Port {
			t.Errorf("port %d with payload %d", in.Port, buf[0])
		}
		seen[in.Port] = true
		in.Conn.Close()
	}
	if len(seen) != n {
		t.Errorf("got %d distinct messages, want %d", len(seen), n)
	}
}

func socketPair() (*os.File, *os.File, error) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}
	return os.NewFile(uintptr(fds[0]), "a"), os.NewFile(uintptr(fds[1]), "b"), nil
}

func TestRecvInboundMalformed(t *testing.T) {
	a, b, err := socketPair()
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	defer b.Close()
	for name, send := range map[string]func(r *rig){
		"no descriptor": func(r *rig) { r.sendRaw(t, encodeInbound(80)) },
		"two descriptors": func(r *rig) {
			r.sendRaw(t, encodeInbound(80), int(a.Fd()), int(b.Fd()))
		},
		"port zero":        func(r *rig) { r.sendRaw(t, encodeInbound(0), int(a.Fd())) },
		"signal with a fd": func(r *rig) { r.sendRaw(t, encodeSignal(unix.SIGTERM), int(a.Fd())) },
	} {
		r := newRig(t)
		send(r)
		if _, err := r.s.Recv(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestHostRefusesInbound(t *testing.T) {
	a, b, err := socketPair()
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	defer b.Close()
	r := newRig(t)
	r.sendRaw(t, encodeInbound(80), int(a.Fd()))
	waitClosed(t, r.l.Done(), "channel close")
}

func TestStoppedReports(t *testing.T) {
	r := newRig(t)
	for i := 0; i < 3; i++ {
		if err := r.s.SendStopped(); err != nil {
			t.Fatal(err)
		}
		waitClosed(t, r.l.Stopped(), "stopped")
	}
}

func TestStoppedReportsMergeInChannel(t *testing.T) {
	r := newRig(t)
	for i := 0; i < 5; i++ {
		if err := r.s.SendStopped(); err != nil {
			t.Fatal(err)
		}
	}
	// The reports must not block the read loop. A malformed packet after them
	// ends the channel, so the loop read all five, and one token is waiting.
	r.sendRaw(t, []byte{99})
	waitClosed(t, r.l.Done(), "done")
	waitClosed(t, r.l.Stopped(), "stopped")
	select {
	case <-r.l.Stopped():
		t.Fatal("five reports must merge into one token")
	default:
	}
}
