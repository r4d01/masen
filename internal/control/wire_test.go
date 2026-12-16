package control

import (
	"testing"

	"golang.org/x/sys/unix"
)

func TestSignalRoundTrip(t *testing.T) {
	got, err := decodeSignal(encodeSignal(unix.SIGTERM))
	if err != nil || got != unix.SIGTERM {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestDecodeSignalMalformed(t *testing.T) {
	for name, b := range map[string][]byte{
		"empty":      {},
		"short":      {msgSignal, 0, 0, 15},
		"long":       {msgSignal, 0, 0, 0, 15, 0},
		"wrong type": {msgStarted, 0, 0, 0, 15},
		"zero":       {msgSignal, 0, 0, 0, 0},
		"huge":       {msgSignal, 0, 0, 1, 0},
	} {
		if _, err := decodeSignal(b); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestClassifyHost(t *testing.T) {
	tests := []struct {
		name string
		b    []byte
		fds  int
		ok   bool
		kind hostMsg
	}{
		{"conn", []byte{msgConn}, 1, true, hostConn},
		{"conn no fd", []byte{msgConn}, 0, false, 0},
		{"conn two fds", []byte{msgConn}, 2, false, 0},
		{"started", []byte{msgStarted}, 0, true, hostStarted},
		{"started with fd", []byte{msgStarted}, 1, false, 0},
		{"signal from sandbox", encodeSignal(unix.SIGINT), 0, false, 0},
		{"unknown", []byte{99}, 0, false, 0},
		{"empty", nil, 0, false, 0},
		{"long", []byte{msgConn, 0}, 1, false, 0},
	}
	for _, tt := range tests {
		kind, err := classifyHost(tt.b, tt.fds, false)
		if (err == nil) != tt.ok || (tt.ok && kind != tt.kind) {
			t.Errorf("%s: kind %v err %v", tt.name, kind, err)
		}
	}
}

func TestSetCloexec(t *testing.T) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fds[0])
	defer unix.Close(fds[1])
	if err := SetCloexec(fds[0]); err != nil {
		t.Fatal(err)
	}
	f, _ := unix.FcntlInt(uintptr(fds[0]), unix.F_GETFD, 0)
	if f&unix.FD_CLOEXEC == 0 {
		t.Fatal("FD_CLOEXEC not set")
	}
	if SetCloexec(-1) == nil {
		t.Fatal("expected error for bad descriptor")
	}
}

func TestInboundRoundTrip(t *testing.T) {
	got, err := decodeInbound(encodeInbound(8080))
	if err != nil || got != 8080 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestDecodeInboundMalformed(t *testing.T) {
	for name, b := range map[string][]byte{
		"empty":      {},
		"short":      {msgInbound, 0},
		"long":       {msgInbound, 0, 80, 0},
		"wrong type": {msgSignal, 0, 80},
		"port zero":  {msgInbound, 0, 0},
	} {
		if _, err := decodeInbound(b); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestDecodeSandboxDescriptorCount(t *testing.T) {
	if _, err := decodeSandbox(encodeSignal(unix.SIGINT), []int{5}); err == nil {
		t.Error("signal with a descriptor accepted")
	}
	if _, err := decodeSandbox(encodeInbound(80), nil); err == nil {
		t.Error("inbound without a descriptor accepted")
	}
	if _, err := decodeSandbox(encodeInbound(80), []int{5, 6}); err == nil {
		t.Error("inbound with two descriptors accepted")
	}
}

func TestClassifyHostRefusesInboundAndSignal(t *testing.T) {
	if _, err := classifyHost(encodeInbound(80), 1, true); err == nil {
		t.Error("inbound from the sandbox accepted")
	}
	if _, err := classifyHost(encodeSignal(unix.SIGINT), 0, true); err == nil {
		t.Error("signal from the sandbox accepted")
	}
}

func TestClassifyHostIDE(t *testing.T) {
	for _, tt := range []struct {
		name string
		fds  int
		ide  bool
		ok   bool
	}{
		{"one descriptor", 1, true, true},
		{"no descriptor", 0, true, false},
		{"two descriptors", 2, true, false},
		{"disabled", 1, false, false},
	} {
		kind, err := classifyHost([]byte{msgIDE}, tt.fds, tt.ide)
		if (err == nil) != tt.ok || (tt.ok && kind != hostIDE) {
			t.Errorf("%s: kind %v err %v", tt.name, kind, err)
		}
	}
	if _, err := classifyHost([]byte{msgIDE, 0}, 1, true); err == nil {
		t.Error("long VS Code message accepted")
	}
}
