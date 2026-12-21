package hostrun

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/r4d01/masen/internal/spec"
	"github.com/r4d01/masen/internal/summary"
)

// usageText is the output of --help.
const usageText = `First run in a directory without a project file:

The working directory is writable by default, including .git.
Put masen options before the program. No project file is required.

  masen --mount .:ro ls    List the working directory with a read-only mount
  masen true               Show access and run a command that does nothing

usage: masen [--mount PATH[:MODE]]... [--port ENTRY]...
             [PROGRAM [ARGS...] | --entrypoint NAME]
       masen --inspect [--mount PATH[:MODE]]... [--port ENTRY]... [--entrypoint NAME]
       masen --edit
       masen --import FILE.yaml.tmpl|https://URL.yaml.tmpl|DIRECTORY

Run PROGRAM in a sandbox. Without PROGRAM, run an entrypoint of the project file:
the only one, or the one chosen from a menu.

options:
  --mount PATH[:MODE]  add a mount; MODE is hide, ro (default), overlay, rw or dev
  --port ENTRY         expose a port the program listens on in the sandbox, as
                       PORT, HOSTPORT:PORT or ADDRESS:HOSTPORT:PORT, for example
                       8080:3000 or [::1]:8080:3000
  --entrypoint NAME    run the entrypoint NAME of the project file instead of a program
  --inspect            show what a run gets, then stop: no menu, no port opened,
                       no program started. With --entrypoint, show what that
                       entrypoint gets. Without it, show what masen PROGRAM
                       gets, and list all entrypoints
  --edit               edit the project file of the working directory in $VISUAL or
                       $EDITOR
  --import SOURCE      create the project file of the working directory from a
                       .yaml.tmpl template (a local file or an https:// URL)
                       or from the project file of another directory, edited in
                       $VISUAL or $EDITOR first
  -h, --help           show this help
`

// entrypointFlag is --entrypoint NAME. It counts its uses and keeps its own
// error, because the flag package wraps the error that Set returns.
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

// commandFlags records which of --edit and --import is first on the command
// line. The message about other options then names that flag.
type commandFlags struct{ first string }

// editFlag is the boolean flag --edit.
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
// because the flag package wraps the error that Set returns.
type importFlag struct {
	src string
	n   int
	err error
	cmd *commandFlags
}

const errImportNeedsSource = "--import needs a template file, a URL or a directory"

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
	inspect   bool
	importSrc string
	// entrypoint is the name from --entrypoint. It is empty when the flag is
	// absent.
	entrypoint string
	// program is empty when the command must run an entrypoint.
	program []string
}

var errHelp = flag.ErrHelp

// usageErr is a usage error with its own correction.
type usageErr struct{ msg, hint string }

func (e *usageErr) Error() string { return e.msg }

var (
	errMountNeedsPath     = &usageErr{"--mount needs a path", "Try masen --mount .:ro ls"}
	errPortNeedsMapping   = &usageErr{"--port needs a mapping such as --port 8080:3000", defaultHint}
	errNoProgramNoProject = &usageErr{"no program or project file here", "Try masen --mount .:ro ls, masen --import TEMPLATE, or masen --help"}
	errNoProgramNoEntry   = &usageErr{"no program and no entrypoint in the project file", "Try masen --edit to add entrypoints, or masen --help"}
)

// defaultHint is the correction of a usage error that has no own correction.
const defaultHint = "Try masen --help"

// parseFlags parses args (without the program name). Parsing stops at the
// first argument that is not an option.
func parseFlags(args []string) (options, error) {
	var o options
	var mounts, ports []string
	// valueErr is the error of an empty value, because the flag package
	// wraps the error that a flag function returns.
	var valueErr error
	fs := flag.NewFlagSet("masen", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Func("mount", "", func(v string) error {
		if v == "" {
			valueErr = errMountNeedsPath
			return valueErr
		}
		mounts = append(mounts, v)
		return nil
	})
	fs.Func("port", "", func(v string) error {
		if v == "" {
			valueErr = errPortNeedsMapping
			return valueErr
		}
		ports = append(ports, v)
		return nil
	})
	var inspect bool
	fs.BoolVar(&inspect, "inspect", false, "")
	var cmd commandFlags
	edit := &editFlag{cmd: &cmd}
	imp := &importFlag{cmd: &cmd}
	ep := &entrypointFlag{}
	fs.Var(ep, "entrypoint", "")
	fs.Var(edit, "edit", "")
	fs.Var(imp, "import", "")
	if err := fs.Parse(args); err != nil {
		switch {
		case valueErr != nil:
			return o, valueErr
		case imp.err != nil:
			return o, imp.err
		case ep.err != nil:
			return o, ep.err
		case missingValue(args, err, "mount"):
			return o, errMountNeedsPath
		case missingValue(args, err, "port"):
			return o, errPortNeedsMapping
		case missingValue(args, err, "entrypoint"):
			return o, errors.New("--entrypoint needs a name")
		case missingValue(args, err, "import"):
			return o, errors.New(errImportNeedsSource)
		}
		if name, ok := strings.CutPrefix(err.Error(), "flag provided but not defined: -"); ok {
			return o, fmt.Errorf("unknown option %s", typedOption(args, name))
		}
		return o, err
	}
	o.edit, o.importSrc = edit.on, imp.src
	if o.edit || imp.n > 0 {
		if fs.NFlag() > 1 || imp.n > 1 || fs.NArg() > 0 {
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
	o.inspect = inspect
	switch {
	case inspect && len(o.program) > 0:
		return o, errors.New("--inspect takes no program")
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
// argument. Only then does the flag package report a missing value.
func missingValue(args []string, err error, name string) bool {
	if len(args) == 0 || !strings.HasPrefix(err.Error(), "flag needs an argument") {
		return false
	}
	last := args[len(args)-1]
	return last == "--"+name || last == "-"+name
}

// parseMount splits PATH[:MODE] at the last ':', so a path can contain
// colons. A value without ':' is a path with the default mode. After a ':'
// the mode is necessary and must be a known mode.
func parseMount(v string) (spec.MountEntry, error) {
	i := strings.LastIndex(v, ":")
	if i < 0 {
		return spec.MountEntry{Path: v, Mode: spec.ModeRO}, nil
	}
	if i == 0 {
		return spec.MountEntry{}, errMountNeedsPath
	}
	modeName := v[i+1:]
	mode, err := spec.ParseMode(modeName)
	if err != nil || modeName == "" {
		return spec.MountEntry{}, fmt.Errorf("--mount %q: %q is not a mount mode (use hide, ro, overlay, rw or dev); a path containing a colon needs an explicit mode, for example PATH:ro", v, modeName)
	}
	return spec.MountEntry{Path: v[:i], Mode: mode}, nil
}

// typedOption returns the option NAME as the user wrote it, with its dashes.
// The flag package reports every option with one dash.
func typedOption(args []string, name string) string {
	for _, a := range args {
		typed, _, _ := strings.Cut(a, "=")
		if strings.HasPrefix(typed, "-") && strings.TrimLeft(typed, "-") == name {
			return typed
		}
	}
	return "-" + name
}

// usageError prints a short message with its correction on stderr.
func usageError(stderr io.Writer, err error) int {
	hint := defaultHint
	var u *usageErr
	if errors.As(err, &u) {
		hint = u.hint
	}
	return failf(stderr, "%s. %s", summary.Escape(err.Error()), hint)
}
