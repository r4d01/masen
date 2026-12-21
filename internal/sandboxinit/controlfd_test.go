package sandboxinit

import (
	"testing"

	"github.com/r4d01/masen/internal/bwrap"
	"github.com/r4d01/masen/internal/spec"
)

// sandboxinit does not import bwrap, so this test keeps the two descriptor
// numbers equal.
func TestControlFDAgreesWithBwrap(t *testing.T) {
	if controlFD != bwrap.ControlFD {
		t.Fatalf("sandboxinit controlFD = %d, bwrap.ControlFD = %d", controlFD, bwrap.ControlFD)
	}
}

// sandboxinit does not import spec, so this test keeps the relay port equal
// too.
func TestRelayPortAgreesWithSpec(t *testing.T) {
	if relayPort != spec.RelayPort {
		t.Fatalf("sandboxinit relayPort = %d, spec.RelayPort = %d", relayPort, spec.RelayPort)
	}
}
