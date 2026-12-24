// Package hostrun is the host-side CLI. It parses the flags, does the checks
// that reject unsafe setups, and prints the summary. The function run
// (run.go) starts the sandbox.
package hostrun

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/r4d01/masen/internal/bwrap"
	"github.com/r4d01/masen/internal/escape"
	"github.com/r4d01/masen/internal/forward"
	"github.com/r4d01/masen/internal/menu"
	"github.com/r4d01/masen/internal/project"
	"github.com/r4d01/masen/internal/spec"
	"github.com/r4d01/masen/internal/summary"
)

// deps is everything that main uses on the host, except the file system.
type deps struct {
	getenv           func(string) string
	environ          func() []string
	physicalCwd      func() (string, error)
	executable       func() (string, error)
	lookupBwrap      func() (string, error)
	checkVersion     func(path string, needOverlay bool) error
	stdinIsTerminal  bool
	stderrIsTerminal bool
	chooseEntry      func([]menu.Item) (int, error)
	stdout, stderr   io.Writer
	endBySignal      func(os.Signal)
	run              func(runConfig) int
	edit             func(editConfig) int
	importProject    func(editConfig, string) int
}

// Main runs the role and returns the exit code.
func Main(args []string) int {
	return main(args, deps{
		getenv:      os.Getenv,
		environ:     os.Environ,
		physicalCwd: project.PhysicalCwd,
		executable: func() (string, error) {
			p, err := os.Executable()
			if err != nil {
				return "", err
			}
			return filepath.EvalSymlinks(p)
		},
		lookupBwrap:      bwrap.Lookup,
		checkVersion:     bwrap.CheckVersion,
		stdinIsTerminal:  term.IsTerminal(int(os.Stdin.Fd())),
		stderrIsTerminal: term.IsTerminal(int(os.Stderr.Fd())),
		chooseEntry: func(items []menu.Item) (int, error) {
			return menu.Choose(os.Stdin, os.Stderr, items)
		},
		stdout:        os.Stdout,
		stderr:        os.Stderr,
		endBySignal:   endBySignal,
		run:           run,
		edit:          edit,
		importProject: importProject,
	})
}

// endBySignal gives sig its default action and sends it to this process, so
// that the parent sees that the signal ended masen. It does not return when
// the signal ends the process.
// It returns at once for SIGQUIT (the Go runtime answers it with a stack dump
// and exit code 2), for a signal that is ignored and for a signal that it
// cannot send. It returns after one second when the signal does not end the
// process. The caller then exits with 128+N.
func endBySignal(sig os.Signal) {
	s, ok := sig.(syscall.Signal)
	if !ok || s == syscall.SIGQUIT {
		return
	}
	signal.Reset(s)
	if signal.Ignored(s) || syscall.Kill(os.Getpid(), s) != nil {
		return
	}
	time.Sleep(time.Second) // the signal is on its way
}

// hostFor returns the values that the project file variables take from the host.
func hostFor(getenv func(string) string) project.Host {
	return project.Host{UserID: os.Getuid(), WaylandDisplay: getenv("WAYLAND_DISPLAY")}
}

// failf prints a masen error line and returns the exit code 125. The callers
// must escape the values from the project file, the file system or errors.
func failf(w io.Writer, format string, a ...any) int {
	fmt.Fprintf(w, "masen: "+format+"\n", a...)
	return 125
}

func main(args []string, d deps) int {
	if len(args) == 0 {
		args = []string{"masen"}
	}
	fail := func(err error) int {
		return failf(d.stderr, "%s", escape.String(err.Error()))
	}

	opts, err := parseFlags(args[1:])
	if errors.Is(err, errHelp) {
		fmt.Fprint(d.stdout, usageText)
		return 0
	}
	if err != nil {
		return usageError(d.stderr, err)
	}

	home := d.getenv("HOME")
	// start is the directory where the user typed the command. cwd is the
	// working directory: the --workdir directory, or start.
	start, err := d.physicalCwd()
	if err != nil {
		return fail(fmt.Errorf("cannot find the working directory: %v", err))
	}
	cwd := start
	if opts.workdir != "" {
		if cwd, err = workdirPath(start, opts.workdir); err != nil {
			return fail(err)
		}
	}
	if err := checkCwd(cwd, home); err != nil {
		if opts.edit || opts.importSrc != "" {
			return failf(d.stderr, "does not run in %s; work in a directory below it", escape.String(cwd))
		}
		return fail(err)
	}
	cfg := editConfig{Home: home, Start: start, Cwd: cwd}
	switch {
	case opts.edit:
		return d.edit(cfg)
	case opts.importSrc != "":
		return d.importProject(cfg, opts.importSrc)
	}
	res, err := project.Load(home, cwd, hostFor(d.getenv))
	if err != nil {
		return fail(err)
	}
	prepared, err := prepareProject(res.File, home, cwd)
	if err != nil {
		if res.Found {
			return fail(fmt.Errorf("%s: %w", res.Path, err))
		}
		return fail(err)
	}
	var bwrapPath, entrypoint string
	var program []string
	if !opts.inspect {
		if bwrapPath, err = d.lookupBwrap(); err != nil {
			return fail(err)
		}
	}
	if !opts.inspect || opts.entrypoint != "" {
		var code int
		program, entrypoint, code = chooseProgram(opts, res, d)
		if program == nil {
			return code
		}
	}
	masen, err := d.executable()
	if err != nil {
		return fail(fmt.Errorf("cannot find the masen executable: %v", err))
	}

	in := spec.Input{
		Prepared: prepared.forEntrypoint(entrypoint),
		Start:    start,
		CLI:      cliMounts(opts, cwd),
		CLIPorts: opts.ports,
		Env:      d.environ(),
		Masen:    masen,
	}
	sp, err := spec.Build(in)
	if err != nil {
		return fail(err)
	}

	rw := rwPaths(cwd, sp)
	if err := project.CheckOverlap(home, cwd, rw); err != nil {
		return fail(err)
	}
	if err := checkExecutable("masen", masen, cwd, rw); err != nil {
		return fail(err)
	}
	color := summary.UseColor(d.stderrIsTerminal, d.getenv("NO_COLOR"))
	info := summary.Info{ProjectPath: res.Path, ProjectFound: res.Found, Entrypoint: entrypoint, WorkDir: cwd, Spec: sp}
	if opts.inspect {
		if entrypoint == "" && len(res.File.Entrypoints) > 0 {
			summary.PrintPreviewLabel(d.stderr)
		}
		summary.Print(d.stderr, info, color)
		if entrypoint == "" {
			summary.PrintPlan(d.stderr, planEntries(res.File.Entrypoints), len(opts.mounts)+len(opts.ports) > 0 || opts.workdir != "", color)
		} else {
			summary.PrintNothingRan(d.stderr)
		}
		return 0
	}
	if err := checkExecutable("bwrap", bwrapPath, cwd, rw); err != nil {
		return fail(err)
	}
	if err := d.checkVersion(bwrapPath, bwrap.NeedsOverlay(sp)); err != nil {
		return fail(err)
	}
	argv, files, err := bwrap.Args(sp, cwd, program)
	if err != nil {
		return fail(err)
	}

	fwd, err := forward.Listen(sp.Ports)
	if err != nil {
		closeFiles(files)
		return fail(err)
	}

	summary.Print(d.stderr, info, color)

	return d.run(runConfig{Bwrap: bwrapPath, Argv: argv, Files: files, Forward: fwd, Spec: sp, Color: color})
}

// cliMounts returns the --mount entries. A --workdir mode adds the working
// directory as one more entry, so the merge and conflict rules of --mount
// apply to it.
func cliMounts(opts options, cwd string) []spec.MountEntry {
	if opts.workdirMode == "" {
		return opts.mounts
	}
	return append([]spec.MountEntry{{Path: cwd, Mode: opts.workdirMode}}, opts.mounts...)
}

// workdirPath returns the physical directory that --workdir names. A relative
// path starts at start.
func workdirPath(start, dir string) (string, error) {
	abs, err := project.ResolvePath(start, dir)
	if err != nil {
		return "", fmt.Errorf("--workdir %s: %v", dir, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("--workdir %s: %v", dir, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("--workdir %s is not a directory", dir)
	}
	return abs, nil
}

// maxListedNames is the number of entrypoint names that an error lists.
const maxListedNames = 10

// entrypointNames lists at most maxListedNames names, then "and N more" and
// the line that tells how to see all names.
func entrypointNames(eps []project.Entrypoint) string {
	var names []string
	for i, ep := range eps {
		if i == maxListedNames {
			names = append(names, fmt.Sprintf("and %d more", len(eps)-maxListedNames))
			break
		}
		names = append(names, escape.String(ep.Name))
	}
	list := strings.Join(names, ", ")
	if len(eps) > maxListedNames {
		list += "\nTo see all names, run masen --inspect or masen --edit"
	}
	return list
}

// planEntries returns the name and the profiles of each entrypoint.
func planEntries(eps []project.Entrypoint) []summary.PlanEntry {
	out := make([]summary.PlanEntry, len(eps))
	for i, ep := range eps {
		out[i] = summary.PlanEntry{Name: ep.Name, Use: ep.Use}
	}
	return out
}

// chooseProgram returns the command to run and the name of its entrypoint
// (empty for a program from the command line). The program is one of these:
// the program from the command line, the entrypoint that --entrypoint names,
// the only entrypoint of the project file, or the entrypoint that the user chose
// from the menu.
// When there is no program, it has printed the error. It then returns a nil
// program and the exit code.
func chooseProgram(opts options, res project.Result, d deps) ([]string, string, int) {
	if len(opts.program) > 0 {
		return opts.program, "", 0
	}
	eps := res.File.Entrypoints
	if opts.entrypoint != "" {
		for _, ep := range eps {
			if ep.Name == opts.entrypoint {
				return ep.Command, ep.Name, 0
			}
		}
		switch {
		case !res.Found:
			return nil, "", failf(d.stderr, "--entrypoint %s needs a project file, and there is none for this directory; create one with masen --import SOURCE", escape.String(opts.entrypoint))
		case len(eps) == 0:
			return nil, "", failf(d.stderr, "--entrypoint %s: the project file has no entrypoints; add them with masen --edit", escape.String(opts.entrypoint))
		}
		return nil, "", failf(d.stderr, "no entrypoint %q in the project file; entrypoints: %s", opts.entrypoint, entrypointNames(eps))
	}
	switch len(eps) {
	case 0:
		if res.Found {
			return nil, "", usageError(d.stderr, errNoProgramNoEntry)
		}
		return nil, "", usageError(d.stderr, errNoProgramNoProject)
	case 1:
		return eps[0].Command, eps[0].Name, 0
	}
	if !d.stdinIsTerminal || !d.stderrIsTerminal {
		return nil, "", failf(d.stderr, "choosing an entrypoint needs a terminal; use --entrypoint NAME or give a program; entrypoints: %s", entrypointNames(eps))
	}
	items := make([]menu.Item, len(eps))
	for i, ep := range eps {
		items[i] = menu.Item{Name: ep.Name, Description: ep.Description}
	}
	i, err := d.chooseEntry(items)
	var interrupted menu.Interrupted
	if errors.As(err, &interrupted) {
		d.endBySignal(interrupted.Signal)
		return nil, "", 128 + int(interrupted.Signal.(syscall.Signal)) // only when endBySignal returns
	}
	if errors.Is(err, menu.ErrCancelled) {
		return nil, "", failf(d.stderr, "no entrypoint chosen")
	}
	if errors.Is(err, menu.ErrDoesNotFit) {
		return nil, "", failf(d.stderr, "%s\nEntrypoints: %s", err, entrypointNames(eps))
	}
	if err != nil {
		return nil, "", failf(d.stderr, "%s", escape.String(err.Error()))
	}
	return eps[i].Command, eps[i].Name, 0
}
