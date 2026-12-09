package sandboxinit

import (
	"testing"

	"github.com/r4d01/masen/internal/bwrap"
)

// sandboxinit doesn't import bwrap, so the two descriptor numbers must be
// kept equal by this test.
func TestControlFDAgreesWithBwrap(t *testing.T) {
	if controlFD != bwrap.ControlFD {
		t.Fatalf("sandboxinit controlFD = %d, bwrap.ControlFD = %d", controlFD, bwrap.ControlFD)
	}
}
