package hostrun

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/r4d01/masen/internal/profile"
	"github.com/r4d01/masen/internal/summary"
)

// createEnv holds what create takes from the process, so tests can replace it.
type createEnv struct {
	readForEdit    func(home, cwd string) (profile.Original, error)
	save           func(home string, orig profile.Original, data []byte) error
	stdout, stderr io.Writer
}

func defaultCreateEnv() createEnv {
	return createEnv{readForEdit: profile.ReadForEdit, save: profile.Save, stdout: os.Stdout, stderr: os.Stderr}
}

// create runs masen --create: it writes the empty template as the current
// folder's profile and prints only its path on stdout.
func create(cfg editConfig) int {
	return createWith(cfg, defaultCreateEnv())
}

func createWith(cfg editConfig, env createEnv) int {
	orig, err := env.readForEdit(cfg.Home, cfg.Cwd)
	if err != nil {
		return failf(env.stderr, "%s", summary.Escape(err.Error()))
	}
	if orig.Exists {
		return createExists(env.stderr, orig.Path)
	}
	if err := env.save(cfg.Home, orig, profile.Template(cfg.Cwd)); err != nil {
		var c *profile.Conflict
		if errors.As(err, &c) {
			return createExists(env.stderr, orig.Path)
		}
		return failf(env.stderr, "%s", summary.Escape(err.Error()))
	}
	fmt.Fprintln(env.stdout, orig.Path)
	return 0
}

func createExists(stderr io.Writer, path string) int {
	return failf(stderr, "%s already exists; edit it with masen --edit, or overwrite it with masen --init", summary.Escape(path))
}
