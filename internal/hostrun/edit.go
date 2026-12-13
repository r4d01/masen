package hostrun

import (
	"fmt"

	"github.com/r4d01/masen/internal/profile"
	"github.com/r4d01/masen/internal/summary"
)

// editConfig is what the --edit, --init and --create entry points need.
type editConfig struct {
	Home string
	Cwd  string // physical current folder
}

// edit runs masen --edit and returns masen's exit code.
func edit(cfg editConfig) int {
	return editWith(cfg, defaultEditEnv())
}

func editWith(cfg editConfig, env editEnv) int {
	orig, err := profile.ReadForEdit(cfg.Home, cfg.Cwd)
	if err != nil {
		fmt.Fprintf(env.stderr, "masen: %s\n", summary.Escape(err.Error()))
		return 125
	}
	if !orig.Exists {
		fmt.Fprintf(env.stderr, "masen: no profile for %s; run masen --init\n", summary.Escape(cfg.Cwd))
		return 125
	}
	s := &session{cfg: cfg, env: env, orig: orig}
	defer s.startSignals()()
	return s.edit(orig.Data, fromExisting)
}
