// Command masen runs programs in a sandbox.
//
// The first argument selects the role. "__init" (sandbox init) and
// "__connect" (SSH connect helper) are reserved names for internal use.
// Any other argument starts the host-side CLI.
package main

import (
	"os"

	"github.com/r4d01/masen/internal/connect"
	"github.com/r4d01/masen/internal/hostrun"
	"github.com/r4d01/masen/internal/sandboxinit"
)

type roles struct {
	init, connect, host func(args []string) int
}

var defaultRoles = roles{
	init:    sandboxinit.Main,
	connect: connect.Main,
	host:    hostrun.Main,
}

// dispatch selects the role from args[1] and returns its exit code.
func dispatch(args []string, r roles) int {
	if len(args) > 1 {
		switch args[1] {
		case "__init":
			return r.init(args)
		case "__connect":
			return r.connect(args)
		}
	}
	return r.host(args)
}

func run(args []string) int {
	return dispatch(args, defaultRoles)
}

func main() {
	os.Exit(run(os.Args))
}
