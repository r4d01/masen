// Package connect is the SSH connect helper (role __connect). It is a stub for now.
package connect

import (
	"fmt"
	"os"
)

// Main runs the role and returns the exit code.
func Main(args []string) int {
	fmt.Fprintln(os.Stderr, "masen: not implemented")
	return 125
}
