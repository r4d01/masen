package hostrun

import (
	"errors"
	"fmt"
	"io"

	"github.com/r4d01/masen/internal/profile"
	"github.com/r4d01/masen/internal/summary"
)

// createEnv holds the profile calls create makes, so unit tests can replace them.
type createEnv struct {
	readForEdit func(home, cwd string) (profile.Original, error)
	save        func(home string, orig profile.Original, data []byte) error
}

// create runs masen --create: it writes the empty template as the current
// folder's profile and prints only its path on stdout.
func create(cfg editConfig, stdout, stderr io.Writer) int {
	return createWith(cfg, createEnv{readForEdit: profile.ReadForEdit, save: profile.Save}, stdout, stderr)
}

func createWith(cfg editConfig, env createEnv, stdout, stderr io.Writer) int {
	orig, err := env.readForEdit(cfg.Home, cfg.Cwd)
	if err != nil {
		return createFail(stderr, summary.Escape(err.Error()))
	}
	if orig.Exists {
		return createExists(stderr, orig.Path)
	}
	if err := env.save(cfg.Home, orig, profile.Template(cfg.Cwd)); err != nil {
		var c *profile.Conflict
		if errors.As(err, &c) {
			return createExists(stderr, orig.Path)
		}
		return createFail(stderr, summary.Escape(err.Error()))
	}
	fmt.Fprintln(stdout, orig.Path)
	return 0
}

func createExists(stderr io.Writer, path string) int {
	return createFail(stderr, summary.Escape(path)+" already exists; edit it with masen --edit, or overwrite it with masen --init")
}

func createFail(stderr io.Writer, msg string) int {
	fmt.Fprintf(stderr, "masen: %s\n", msg)
	return 125
}
