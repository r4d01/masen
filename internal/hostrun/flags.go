package hostrun

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/r4d01/masen/internal/spec"
)

const usageText = `usage: masen [--mount PATH[:MODE]]... [--dry-run] PROGRAM [ARGS...]
       masen --init
       masen --create
       masen --edit

Run PROGRAM in a sandbox.

options:
  --mount PATH[:MODE]  add a mount; MODE is hide, ro (default), overlay, rw or dev
  --dry-run            run every check, print the summary and the bwrap
                       command line, and exit without starting anything
  --init               create the profile of the current folder
  --create             write the empty profile template and print its path
  --edit               edit the profile of the current folder in $VISUAL or
                       $EDITOR
  -h, --help           show this help
`

// mountFlag collects the raw --mount values.
type mountFlag []string

func (m *mountFlag) String() string { return strings.Join(*m, ",") }

func (m *mountFlag) Set(v string) error {
	if v == "" {
		return errors.New("--mount needs a path")
	}
	*m = append(*m, v)
	return nil
}

type options struct {
	mounts  []spec.MountEntry
	dryRun  bool
	init    bool
	create  bool
	edit    bool
	program []string
}

var errHelp = flag.ErrHelp

// parseFlags parses args (without the program name). Parsing stops at the
// first argument that isn't an option.
func parseFlags(args []string) (options, error) {
	var o options
	var mounts mountFlag
	fs := flag.NewFlagSet("masen", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Var(&mounts, "mount", "")
	fs.BoolVar(&o.dryRun, "dry-run", false, "")
	fs.BoolVar(&o.init, "init", false, "")
	fs.BoolVar(&o.create, "create", false, "")
	fs.BoolVar(&o.edit, "edit", false, "")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if o.init || o.create || o.edit {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if len(set) > 1 || fs.NArg() > 0 {
			// The first of the three on the command line names the message.
			for _, a := range args[:len(args)-fs.NArg()] {
				name := strings.SplitN(strings.TrimLeft(a, "-"), "=", 2)[0]
				if (name == "init" || name == "create" || name == "edit") && set[name] && strings.HasPrefix(a, "-") {
					return o, fmt.Errorf("--%s takes no other option", name)
				}
			}
		}
		return o, nil
	}
	o.program = fs.Args()
	if len(o.program) == 0 {
		return o, errors.New("no program to run")
	}
	for _, m := range mounts {
		o.mounts = append(o.mounts, parseMount(m))
	}
	return o, nil
}

// parseMount splits PATH[:mode]. The mode is read from after the last ':' only
// when it is a valid, non-empty mode; otherwise the whole value is the path.
func parseMount(v string) spec.MountEntry {
	if i := strings.LastIndex(v, ":"); i >= 0 && i < len(v)-1 {
		if mode, err := spec.ParseMode(v[i+1:]); err == nil {
			return spec.MountEntry{Path: v[:i], Mode: mode}
		}
	}
	return spec.MountEntry{Path: v, Mode: spec.ModeRO}
}

func usageError(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "masen: %v\n%s", err, usageText)
	return 125
}
