package hostrun

import (
	"fmt"
	"io"
)

// create runs masen --create. It is a stub until feature 062.
func create(_ editConfig, _, stderr io.Writer) int {
	fmt.Fprintln(stderr, "masen: --create is not available yet")
	return 125
}
