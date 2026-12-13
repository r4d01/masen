package hostrun

import (
	"fmt"

	"github.com/r4d01/masen/internal/menu"
	"github.com/r4d01/masen/internal/profile"
	"github.com/r4d01/masen/internal/summary"
)

// initProfile runs masen --init.
func initProfile(cfg editConfig) int {
	return initWith(cfg, defaultEditEnv())
}

func initWith(cfg editConfig, env editEnv) int {
	esc := summary.Escape
	path, err := profile.Path(cfg.Home, cfg.Cwd)
	if err != nil {
		fmt.Fprintf(env.stderr, "masen: %s\n", esc(err.Error()))
		return 125
	}
	if !env.isTerminal(env.stdin) || !env.isTerminal(env.stderr) {
		fmt.Fprintf(env.stderr, "masen: --init needs a terminal; %s not changed\n", esc(path))
		return 125
	}
	orig, err := profile.ReadForEdit(cfg.Home, cfg.Cwd)
	if err != nil {
		fmt.Fprintf(env.stderr, "masen: %s\n", esc(err.Error()))
		return 125
	}
	s := &session{cfg: cfg, env: env, orig: orig}
	defer s.startSignals()()

	if orig.Exists {
		line, sig := s.askLine(esc(path) + " already exists and will be overwritten. Continue? [y/N] ")
		if sig != nil {
			return s.abort(sig)
		}
		if !yes(line) {
			s.say("%s not changed", esc(path))
			return 125
		}
	}

	// Feature 065 inserts the clone candidates and the Clone existing?
	// question here.

	if sig, ok := s.pending(); ok {
		return s.abort(sig)
	}
	title := "masen: new profile " + esc(path) + "\nStart from (arrows move, Space selects, Enter confirms, Esc cancels):"
	color := summary.UseColor(true, env.getenv("NO_COLOR"))
	starters := profile.Starters()
	res, err := env.menu(env.stdin, env.stderr, menu.Checkbox, title, starterRows(starters), color, s.sigs)
	switch {
	case err != nil:
		s.say("%s; %s not changed", esc(err.Error()), esc(path))
		return 125
	case res.Signal != nil:
		return s.abort(res.Signal)
	case res.Cancelled:
		s.say("cancelled; %s not changed", esc(path))
		return 125
	}
	names := make([]string, len(res.Selected))
	for i, idx := range res.Selected {
		names[i] = starters[idx].Name
	}
	fmt.Fprintln(env.stderr, startingLine(names))
	if len(names) == 0 {
		return s.edit(profile.Template(cfg.Cwd), fromTemplate)
	}
	return s.edit(profile.StarterText(cfg.Cwd, names), fromStarters)
}
