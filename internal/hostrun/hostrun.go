// Package hostrun is the host-side CLI: flag parsing, the checks that refuse
// unsafe setups, and the summary. The sandbox itself is started by
// run (run.go).
package hostrun

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/term"

	"github.com/r4d01/masen/internal/bwrap"
	"github.com/r4d01/masen/internal/forward"
	"github.com/r4d01/masen/internal/ide"
	"github.com/r4d01/masen/internal/profile"
	"github.com/r4d01/masen/internal/spec"
	"github.com/r4d01/masen/internal/summary"
)

// deps is everything main touches on the host outside the file system.
type deps struct {
	getenv           func(string) string
	environ          func() []string
	physicalCwd      func() (string, error)
	executable       func() (string, error)
	lookupBwrap      func() (string, error)
	findIDE          func(home, cwd string) (ide.Lock, bool)
	checkVersion     func(path string, needOverlay bool) error
	stderrIsTerminal bool
	stdout, stderr   io.Writer
	run              func(runConfig) int
	edit             func(editConfig) int
	importProfile    func(editConfig, string) int
}

// Main runs the role and returns the exit code.
func Main(args []string) int {
	return main(args, deps{
		getenv:      os.Getenv,
		environ:     os.Environ,
		physicalCwd: profile.PhysicalCwd,
		executable: func() (string, error) {
			p, err := os.Executable()
			if err != nil {
				return "", err
			}
			return filepath.EvalSymlinks(p)
		},
		lookupBwrap:      bwrap.Lookup,
		findIDE:          ide.Find,
		checkVersion:     bwrap.CheckVersion,
		stderrIsTerminal: term.IsTerminal(int(os.Stderr.Fd())),
		stdout:           os.Stdout,
		stderr:           os.Stderr,
		run:              run,
		edit:             edit,
		importProfile:    importProfile,
	})
}

// failf prints a masen error line and returns the exit code 125. Callers
// escape the values that come from the profile, the file system or errors.
func failf(w io.Writer, format string, a ...any) int {
	fmt.Fprintf(w, "masen: "+format+"\n", a...)
	return 125
}

func main(args []string, d deps) int {
	if len(args) == 0 {
		args = []string{"masen"}
	}
	fail := func(err error) int {
		return failf(d.stderr, "%s", summary.Escape(err.Error()))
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
	cwd, err := d.physicalCwd()
	if err != nil {
		return fail(fmt.Errorf("cannot find the current folder: %v", err))
	}
	if err := checkCwd(cwd, home); err != nil {
		if opts.edit || opts.importSrc != "" {
			fmt.Fprintf(d.stderr, "masen does not run in %s; work in a project folder below it\n", summary.Escape(cwd))
			return 125
		}
		return fail(err)
	}
	cfg := editConfig{Home: home, Cwd: cwd}
	switch {
	case opts.edit:
		return d.edit(cfg)
	case opts.importSrc != "":
		return d.importProfile(cfg, opts.importSrc)
	}
	res, err := profile.Load(home, cwd)
	if err != nil {
		return fail(err)
	}
	masen, err := d.executable()
	if err != nil {
		return fail(fmt.Errorf("cannot find the masen executable: %v", err))
	}

	in := spec.Input{
		CLI:      opts.mounts,
		Ports:    res.Profile.Ports,
		CLIPorts: opts.ports,
		Allow:    res.Profile.Allow,
		EnvKeys:  res.Profile.Env,
		Cwd:      cwd,
		Env:      d.environ(),
		Masen:    masen,
	}
	in.Profile = specMounts(res.Profile.Mounts)
	if res.Profile.Claude.IDE {
		// IDEDir is set whether or not a window matches, so spec refuses a
		// lock folder that the sandbox could write in every case.
		in.IDEDir = ide.Dir(home)
		if lock, ok := d.findIDE(home, cwd); ok {
			in.IDE = &spec.IDE{Lock: lock.Path, Port: lock.Port}
		}
	}
	sp, err := spec.Build(in)
	if err != nil {
		return fail(err)
	}

	rw := rwPaths(cwd, sp)
	if err := profile.CheckOverlap(home, cwd, rw); err != nil {
		return fail(err)
	}
	bwrapPath, err := d.lookupBwrap()
	if err != nil {
		return fail(err)
	}
	if err := checkExecutable("bwrap", bwrapPath, cwd, rw); err != nil {
		return fail(err)
	}
	if err := checkExecutable("masen", masen, cwd, rw); err != nil {
		return fail(err)
	}
	if err := d.checkVersion(bwrapPath, bwrap.NeedsOverlay(sp)); err != nil {
		return fail(err)
	}
	argv, files, err := bwrap.Args(sp, cwd, opts.program)
	if err != nil {
		return fail(err)
	}

	fwd, err := forward.Listen(sp.Ports)
	if err != nil {
		closeFiles(files)
		return fail(err)
	}

	color := summary.UseColor(d.stderrIsTerminal, d.getenv("NO_COLOR"))
	summary.Print(d.stderr, summary.Info{ProfilePath: res.Path, ProfileFound: res.Found, IDE: bool(res.Profile.Claude.IDE), Folder: cwd, Spec: sp}, color)

	return d.run(runConfig{Bwrap: bwrapPath, Argv: argv, Files: files, Forward: fwd, Spec: sp, Color: color})
}

// specMounts maps a profile's mounts to spec entries.
func specMounts(mounts []profile.Mount) []spec.MountEntry {
	var out []spec.MountEntry
	for _, m := range mounts {
		out = append(out, spec.MountEntry{Path: m.Path, Mode: spec.Mode(m.Mode)})
	}
	return out
}
