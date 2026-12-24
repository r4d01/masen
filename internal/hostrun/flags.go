package hostrun

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/r4d01/masen/internal/escape"
	"github.com/r4d01/masen/internal/spec"
)

// usageText is the output of --help.
const usageText = `First run in a directory without a project file:

The working directory is writable by default, including .git.
Put masen options before the program. No project file is required.

  masen --mount .:ro ls    List the working directory with a read-only mount
  masen true               Show access and run a command that does nothing

usage: masen [--workdir PATH[:MODE]] [--mount PATH[:MODE]]... [--port ENTRY]...
             [PROGRAM [ARGS...] | --entrypoint NAME]
       masen --inspect [--workdir PATH[:MODE]] [--mount PATH[:MODE]]... [--port ENTRY]...
             [--entrypoint NAME]
       masen --edit [--workdir PATH]
       masen --import FILE.yaml.tmpl|https://URL.yaml.tmpl|DIRECTORY
             [--workdir PATH]

Run PROGRAM in a sandbox. Without PROGRAM, run an entrypoint of the project file:
the only one, or the one chosen from a menu.

options:
  --workdir PATH[:MODE]
                       use the directory PATH as the working directory, not the
                       current directory. MODE is ro, overlay or rw. Without
                       MODE, the project file or the default rw applies.
                       Relative --mount paths still start in the current
                       directory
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

type options struct {
	// workdir is the path from --workdir. It is empty when the flag is absent.
	workdir string
	// workdirMode is the mode from --workdir PATH:MODE. It is empty when the
	// value has no mode.
	workdirMode spec.Mode
	mounts      []spec.MountEntry
	ports       []string
	edit        bool
	inspect     bool
	importSrc   string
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
	errNoProgramNoProject = &usageErr{"no program or project file here", "Try masen --mount .:ro ls, masen --import SOURCE, or masen --help"}
	errNoProgramNoEntry   = &usageErr{"no program and no entrypoint in the project file", "Try masen --edit to add entrypoints, or masen --help"}
)

// defaultHint is the correction of a usage error that has no own correction.
const defaultHint = "Try masen --help"

var (
	errWorkdirNeedsPath    = errors.New("--workdir needs a directory")
	errEntrypointNeedsName = errors.New("--entrypoint needs a name")
	errImportNeedsSource   = errors.New("--import needs a template file, a URL or a directory")
)

// parseFlags parses args (without the program name). Parsing stops at the
// first argument that is not an option.
func parseFlags(args []string) (options, error) {
	var o options
	var mounts, ports []string
	var entrypointCount, importCount, workdirCount int
	// firstCommand is "edit" or "import", whichever is first on the command
	// line. The message about other options then names that option.
	var firstCommand string
	fs := flag.NewFlagSet("masen", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	// An omitted value and an empty value give the same error. The flag
	// package wraps the error of a flag function, so valueFlag keeps the
	// original error. missing finds it by option name.
	var emptyValue error
	missing := map[string]error{}
	valueFlag := func(name string, needsValue error, use func(string)) {
		missing[name] = needsValue
		fs.Func(name, "", func(v string) error {
			if v == "" {
				emptyValue = needsValue
				return needsValue
			}
			use(v)
			return nil
		})
	}
	valueFlag("mount", errMountNeedsPath, func(v string) { mounts = append(mounts, v) })
	valueFlag("port", errPortNeedsMapping, func(v string) { ports = append(ports, v) })
	var workdirValue string
	valueFlag("workdir", errWorkdirNeedsPath, func(v string) {
		workdirValue = v
		workdirCount++
	})
	valueFlag("entrypoint", errEntrypointNeedsName, func(v string) {
		o.entrypoint = v
		entrypointCount++
	})
	valueFlag("import", errImportNeedsSource, func(v string) {
		o.importSrc = v
		importCount++
		if firstCommand == "" {
			firstCommand = "import"
		}
	})
	fs.BoolVar(&o.inspect, "inspect", false, "")
	fs.BoolFunc("edit", "", func(v string) error {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return err
		}
		o.edit = b
		if b && firstCommand == "" {
			firstCommand = "edit"
		}
		return nil
	})

	if err := fs.Parse(args); err != nil {
		if emptyValue != nil {
			return o, emptyValue
		}
		if len(args) > 0 && strings.HasPrefix(err.Error(), "flag needs an argument") {
			// The flag package reports a missing value only for the last
			// argument.
			last := strings.TrimPrefix(strings.TrimPrefix(args[len(args)-1], "-"), "-")
			if needsValue, ok := missing[last]; ok {
				return o, needsValue
			}
		}
		if name, ok := strings.CutPrefix(err.Error(), "flag provided but not defined: -"); ok {
			return o, fmt.Errorf("unknown option %s", typedOption(args, name))
		}
		return o, err
	}
	if workdirCount > 1 {
		return o, errors.New("--workdir can be given only once")
	}
	if workdirCount == 1 {
		var err error
		if o.workdir, o.workdirMode, err = parseWorkdir(workdirValue); err != nil {
			return o, err
		}
	}
	if o.edit || importCount > 0 {
		others := fs.NFlag() - 1
		if workdirCount == 1 {
			others--
		}
		if others > 0 || importCount > 1 || fs.NArg() > 0 {
			return o, fmt.Errorf("--%s takes no other option except --workdir", firstCommand)
		}
		if o.workdirMode != "" {
			return o, fmt.Errorf("--%s takes no mode for --workdir", firstCommand)
		}
		return o, nil
	}
	o.program = fs.Args()
	switch {
	case entrypointCount > 1:
		return o, errors.New("--entrypoint can be given only once")
	case entrypointCount == 1 && len(o.program) > 0:
		return o, errors.New("--entrypoint takes no program")
	case o.inspect && len(o.program) > 0:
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

// splitPathMode splits PATH[:MODE] at the last ':', so a path can contain
// colons. hasMode is false when v has no ':'.
func splitPathMode(v string) (path, mode string, hasMode bool) {
	i := strings.LastIndex(v, ":")
	if i < 0 {
		return v, "", false
	}
	return v[:i], v[i+1:], true
}

// parseMount parses the value of --mount. A value without a mode gets the
// mode ro. After a ':' the mode is necessary and must be a known mode.
func parseMount(v string) (spec.MountEntry, error) {
	path, modeName, hasMode := splitPathMode(v)
	if !hasMode {
		return spec.MountEntry{Path: v, Mode: spec.ModeRO}, nil
	}
	if path == "" {
		return spec.MountEntry{}, errMountNeedsPath
	}
	mode, err := spec.ParseMode(modeName)
	if err != nil || modeName == "" {
		return spec.MountEntry{}, fmt.Errorf("--mount %q: %q is not a mount mode (use hide, ro, overlay, rw or dev); a path containing a colon needs an explicit mode, for example PATH:ro", v, modeName)
	}
	return spec.MountEntry{Path: path, Mode: mode}, nil
}

// parseWorkdir parses the value of --workdir. A value without ':' has no
// mode, so the project file or the default decides. After a ':' the mode is
// necessary and must be ro, overlay or rw.
func parseWorkdir(v string) (string, spec.Mode, error) {
	path, modeName, hasMode := splitPathMode(v)
	if !hasMode {
		return v, "", nil
	}
	if path == "" {
		return "", "", errWorkdirNeedsPath
	}
	switch mode := spec.Mode(modeName); mode {
	case spec.ModeRO, spec.ModeOverlay, spec.ModeRW:
		return path, mode, nil
	}
	return "", "", fmt.Errorf("--workdir %q: %q is not a working directory mode (use ro, overlay or rw); a path containing a colon needs an explicit mode, for example PATH:rw", v, modeName)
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
	return failf(stderr, "%s. %s", escape.String(err.Error()), hint)
}
