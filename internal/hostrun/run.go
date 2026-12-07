package hostrun

import (
	"fmt"
	"os"

	"github.com/r4d01/masen/internal/spec"
)

// runConfig is everything the run entry point needs. run owns Files and must
// close them.
type runConfig struct {
	Bwrap string // resolved path of bwrap
	Argv  []string
	Files []*os.File // data descriptors for bwrap, in order
	Spec  spec.Spec
	Color bool
}

// run starts the sandbox. It is a stub until 013-hostrun-run replaces this file.
func run(cfg runConfig) int {
	for _, f := range cfg.Files {
		f.Close()
	}
	fmt.Fprintln(os.Stderr, "masen: running the sandbox is not implemented yet")
	return 125
}
