package hostrun

import (
	"fmt"
	"os"
)

// initProfile runs masen --init. It is a stub until feature 063.
func initProfile(editConfig) int {
	fmt.Fprintln(os.Stderr, "masen: --init is not available yet")
	return 125
}
