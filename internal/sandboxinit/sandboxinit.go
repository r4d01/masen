// Package sandboxinit is the sandbox init (role __init). It is a stub for now.
package sandboxinit

import (
	"fmt"
	"os"
)

// Main runs the role and returns the exit code.
func Main(args []string) int {
	fmt.Fprintln(os.Stderr, "masen: not implemented")
	return 125
}
