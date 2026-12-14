package sandboxinit

import (
	"testing"

	"github.com/r4d01/masen/internal/bwrap"
	"github.com/r4d01/masen/internal/spec"
)

// sandboxinit doesn't import bwrap, so the two descriptor numbers must be
// kept equal by this test.
func TestControlFDAgreesWithBwrap(t *testing.T) {
	if controlFD != bwrap.ControlFD {
		t.Fatalf("sandboxinit controlFD = %d, bwrap.ControlFD = %d", controlFD, bwrap.ControlFD)
	}
}

// sandboxinit doesn't import spec either; the relay port is kept equal here.
func TestRelayPortAgreesWithSpec(t *testing.T) {
	if relayPort != spec.RelayPort {
		t.Fatalf("sandboxinit relayPort = %d, spec.RelayPort = %d", relayPort, spec.RelayPort)
	}
}
