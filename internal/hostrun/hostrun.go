// Package hostrun is the host-side CLI. It is a stub for now.
package hostrun

import (
	"fmt"
	"os"
)

// Main runs the role and returns the exit code.
func Main(args []string) int {
	fmt.Fprintln(os.Stderr, "masen: not implemented")
	return 125
}
