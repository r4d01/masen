// Package hostrun is the host-side CLI: flag parsing, the checks that refuse
// unsafe setups, the summary and --dry-run. The sandbox itself is started by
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
	checkVersion     func(path string, needOverlay bool) error
	stderrIsTerminal bool
	stdout, stderr   io.Writer
	run              func(runConfig) int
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
		checkVersion:     bwrap.CheckVersion,
		stderrIsTerminal: term.IsTerminal(int(os.Stderr.Fd())),
		stdout:           os.Stdout,
		stderr:           os.Stderr,
		run:              run,
	})
}

func main(args []string, d deps) int {
	if len(args) == 0 {
		args = []string{"masen"}
	}
	fail := func(err error) int {
		fmt.Fprintf(d.stderr, "masen: %v\n", err)
		return 125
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
	if opts.profile != "" {
		// "/" is absolute, so only the name can fail here.
		if _, err := profile.Path("/", opts.profile); err != nil {
			return usageError(d.stderr, err)
		}
		if _, err := profile.Path(home, opts.profile); err != nil {
			return fail(err)
		}
	}
	cwd, err := d.physicalCwd()
	if err != nil {
		return fail(fmt.Errorf("cannot find the current folder: %v", err))
	}
	if err := checkCwd(cwd, home); err != nil {
		return fail(err)
	}
	res, err := profile.Load(home, opts.profile, cwd)
	if err != nil {
		return fail(err)
	}
	masen, err := d.executable()
	if err != nil {
		return fail(fmt.Errorf("cannot find the masen executable: %v", err))
	}

	in := spec.Input{
		CLI:     opts.mounts,
		Allow:   res.Profile.Allow,
		EnvKeys: res.Profile.Env,
		Cwd:     cwd,
		Env:     d.environ(),
		Masen:   masen,
	}
	for _, m := range res.Profile.Mounts {
		in.Profile = append(in.Profile, spec.MountEntry{Path: m.Path, Mode: spec.Mode(m.Mode)})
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

	color := summary.UseColor(d.stderrIsTerminal, d.getenv("NO_COLOR"))
	summary.Print(d.stderr, summary.Info{ProfilePath: res.Path, ProfileFound: res.Found, Spec: sp}, color)

	if opts.dryRun {
		for _, f := range files {
			f.Close()
		}
		fmt.Fprintln(d.stderr, bwrap.Shell(argv))
		return 0
	}
	return d.run(runConfig{Bwrap: bwrapPath, Argv: argv, Files: files, Spec: sp, Color: color})
}
