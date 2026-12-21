package hostrun

import (
	"github.com/r4d01/masen/internal/profile"
	"github.com/r4d01/masen/internal/summary"
)

// editConfig holds the values that the --edit entry point needs.
type editConfig struct {
	Home string
	Cwd  string // physical current folder
}

// edit runs masen --edit and returns the exit code of masen.
func edit(cfg editConfig) int {
	return editWith(cfg, defaultEditEnv())
}

func editWith(cfg editConfig, env editEnv) int {
	orig, err := profile.ReadForEdit(cfg.Home, cfg.Cwd)
	if err != nil {
		return failf(env.stderr, "%s", summary.Escape(err.Error()))
	}
	if !orig.Exists {
		return failf(env.stderr, "no profile for %s; create one with masen --import <file or URL>", summary.Escape(cfg.Cwd))
	}
	s, stop := newSession(cfg, env, orig)
	defer stop()
	return s.edit(orig.Data)
}
