package hostrun

import (
	"github.com/r4d01/masen/internal/escape"
	"github.com/r4d01/masen/internal/project"
)

// editConfig holds the values that the --edit entry point needs.
type editConfig struct {
	Home string
	// Start is the physical directory where the user typed the command. A
	// relative source path starts here.
	Start string
	Cwd   string // physical working directory
}

// edit runs masen --edit and returns the exit code of masen.
func edit(cfg editConfig) int {
	return editWith(cfg, defaultEditEnv())
}

func editWith(cfg editConfig, env editEnv) int {
	orig, err := project.LockForEdit(cfg.Home, cfg.Cwd)
	if err != nil {
		return failf(env.stderr, "%s", escape.String(err.Error()))
	}
	if !orig.Exists {
		return failf(env.stderr, "no project file for %s; create one with masen --import SOURCE", escape.String(cfg.Cwd))
	}
	// The session holds the lock until it ends. The deferred call keeps the file
	// reachable, and every return path releases it.
	defer orig.Unlock()
	s, stop := newSession(cfg, env, orig)
	defer stop()
	return s.edit(orig.Data)
}
