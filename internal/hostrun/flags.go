package hostrun

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/r4d01/masen/internal/spec"
)

const usageText = `usage: masen [--mount PATH[:MODE]]... [--port ENTRY]...
             [PROGRAM [ARGS...] | --entrypoint NAME]
       masen --edit
       masen --import FILE.yaml.tmpl|https://URL.yaml.tmpl

Run PROGRAM in a sandbox. Without PROGRAM, run an entrypoint of the profile:
the only one, or the one chosen from a menu.

options:
  --mount PATH[:MODE]  add a mount; MODE is hide, ro (default), overlay, rw or dev
  --port ENTRY         expose a port the program listens on in the sandbox, as
                       PORT, HOSTPORT:PORT or ADDRESS:HOSTPORT:PORT, for example
                       8080:3000 or [::1]:8080:3000
  --entrypoint NAME    run the entrypoint NAME of the profile instead of a program
  --edit               edit the profile of the current folder in $VISUAL or
                       $EDITOR
  --import SOURCE      create the profile of the current folder from a
                       .yaml.tmpl template (a local file or an https:// URL),
                       edited in $VISUAL or $EDITOR first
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

// portFlag collects the raw --port values.
type portFlag []string

func (p *portFlag) String() string { return strings.Join(*p, ",") }

func (p *portFlag) Set(v string) error {
	if v == "" {
		return errors.New("--port needs a port entry")
	}
	*p = append(*p, v)
	return nil
}

// entrypointFlag is --entrypoint NAME. It counts its uses and keeps its own
// error, because the flag package wraps what Set returns.
type entrypointFlag struct {
	name string
	n    int
	err  error
}

func (e *entrypointFlag) String() string { return e.name }

func (e *entrypointFlag) Set(v string) error {
	if v == "" {
		e.err = errors.New("--entrypoint needs a name")
		return e.err
	}
	e.name = v
	e.n++
	return nil
}

// commandFlags records which of --edit and --import came first on the
// command line, so the message about other options names that one.
type commandFlags struct{ first string }

// editFlag is the boolean --edit.
type editFlag struct {
	on  bool
	cmd *commandFlags
}

func (e *editFlag) String() string   { return strconv.FormatBool(e.on) }
func (e *editFlag) IsBoolFlag() bool { return true }

func (e *editFlag) Set(v string) error {
	b, err := strconv.ParseBool(v)
	if err != nil {
		return err
	}
	e.on = b
	if b && e.cmd.first == "" {
		e.cmd.first = "edit"
	}
	return nil
}

// importFlag is --import SOURCE. It counts its uses and keeps its own error,
// because the flag package wraps what Set returns.
type importFlag struct {
	src string
	n   int
	err error
	cmd *commandFlags
}

const errImportNeedsSource = "--import needs a template file or URL"

func (i *importFlag) String() string { return i.src }

func (i *importFlag) Set(v string) error {
	if v == "" {
		i.err = errors.New(errImportNeedsSource)
		return i.err
	}
	i.src = v
	i.n++
	if i.cmd.first == "" {
		i.cmd.first = "import"
	}
	return nil
}

type options struct {
	mounts    []spec.MountEntry
	ports     []string
	edit      bool
	importSrc string
	// entrypoint is the name given with --entrypoint; empty when absent.
	entrypoint string
	// program is empty when an entrypoint is to be run.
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
	var ports portFlag
	fs.Var(&ports, "port", "")
	var cmd commandFlags
	edit := &editFlag{cmd: &cmd}
	imp := &importFlag{cmd: &cmd}
	ep := &entrypointFlag{}
	fs.Var(ep, "entrypoint", "")
	fs.Var(edit, "edit", "")
	fs.Var(imp, "import", "")
	if err := fs.Parse(args); err != nil {
		switch {
		case imp.err != nil:
			return o, imp.err
		case ep.err != nil:
			return o, ep.err
		case missingValue(args, err, "entrypoint"):
			return o, errors.New("--entrypoint needs a name")
		case missingValue(args, err, "import"):
			return o, errors.New(errImportNeedsSource)
		}
		return o, err
	}
	o.edit, o.importSrc = edit.on, imp.src
	if o.edit || imp.n > 0 {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if len(set) > 1 || imp.n > 1 || fs.NArg() > 0 {
			return o, fmt.Errorf("--%s takes no other option", cmd.first)
		}
		return o, nil
	}
	o.program = fs.Args()
	o.entrypoint = ep.name
	switch {
	case ep.n > 1:
		return o, errors.New("--entrypoint can be given only once")
	case ep.n == 1 && len(o.program) > 0:
		return o, errors.New("--entrypoint takes no program")
	}
	o.ports = ports
	for _, m := range mounts {
		entry, err := parseMount(m)
		if err != nil {
			return o, err
		}
		o.mounts = append(o.mounts, entry)
	}
	return o, nil
}

// missingValue reports that parsing failed because the flag was the last
// argument. Only then does the flag package complain about a missing value.
func missingValue(args []string, err error, name string) bool {
	if len(args) == 0 || !strings.HasPrefix(err.Error(), "flag needs an argument") {
		return false
	}
	last := args[len(args)-1]
	return last == "--"+name || last == "-"+name
}

// parseMount splits PATH[:MODE] at the last ':', so a path may contain colons.
// A value without ':' is a path with the default mode; after a ':' the mode
// is required and must be a known one.
func parseMount(v string) (spec.MountEntry, error) {
	i := strings.LastIndex(v, ":")
	if i < 0 {
		return spec.MountEntry{Path: v, Mode: spec.ModeRO}, nil
	}
	if i == 0 {
		return spec.MountEntry{}, errors.New("--mount needs a path")
	}
	modeName := v[i+1:]
	mode, err := spec.ParseMode(modeName)
	if err != nil || modeName == "" {
		return spec.MountEntry{}, fmt.Errorf("--mount %q: %q is not a mount mode (use hide, ro, overlay, rw or dev); a path containing a colon needs an explicit mode, for example PATH:ro", v, modeName)
	}
	return spec.MountEntry{Path: v[:i], Mode: mode}, nil
}

func usageError(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "masen: %v\n%s", err, usageText)
	return 125
}
