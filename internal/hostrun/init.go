package hostrun

import (
	"fmt"
	"sort"
	"strings"

	"github.com/r4d01/masen/internal/menu"
	"github.com/r4d01/masen/internal/profile"
	"github.com/r4d01/masen/internal/spec"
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

	cands, left, err := profile.Candidates(cfg.Home, cfg.Cwd)
	if err != nil {
		s.say("%s; %s not changed", esc(err.Error()), esc(path))
		return 125
	}
	kept := cands[:0]
	for _, c := range cands {
		if spec.Check(specMounts(c.Profile.Mounts), c.Profile.Allow, c.Profile.Env, cfg.Home) != nil {
			left = append(left, c.File)
			continue
		}
		kept = append(kept, c)
	}
	cands = kept
	sort.Strings(left)
	if len(left) > 0 {
		escaped := make([]string, len(left))
		for i, n := range left {
			escaped[i] = esc(n)
		}
		s.say("not offered for cloning (fails masen's checks or has no profileId): %s", strings.Join(escaped, ", "))
	}
	color := summary.UseColor(true, env.getenv("NO_COLOR"))
	if len(cands) > 0 {
		if sig, ok := s.pending(); ok {
			return s.abort(sig)
		}
		line, sig := s.askLine("Clone existing? [y/n] ")
		if sig != nil {
			return s.abort(sig)
		}
		clone, ok := cloneAnswer(line)
		if !ok {
			s.say("cancelled; %s not changed", esc(path))
			return 125
		}
		if clone {
			if sig, ok := s.pending(); ok {
				return s.abort(sig)
			}
			sorted, rows := cloneRows(cands)
			title := "masen: new profile " + esc(path) + "\nClone (arrows move, Enter picks, Esc cancels):"
			res, err := env.menu(env.stdin, env.stderr, menu.Single, title, rows, color, s.sigs)
			if code, done := s.menuOutcome(res, err, path); done {
				return code
			}
			c := sorted[res.Selected[0]]
			fmt.Fprintf(env.stderr, "masen: cloning %s\n", esc(c.Profile.ID))
			return s.edit(profile.CloneText(cfg.Cwd, c), fromClone)
		}
	}

	if sig, ok := s.pending(); ok {
		return s.abort(sig)
	}
	title := "masen: new profile " + esc(path) + "\nStart from (arrows move, Space selects, Enter confirms, Esc cancels):"
	starters := profile.Starters()
	res, err := env.menu(env.stdin, env.stderr, menu.Checkbox, title, starterRows(starters), color, s.sigs)
	if code, done := s.menuOutcome(res, err, path); done {
		return code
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

// menuOutcome prints the message for a failed, signalled or cancelled menu.
func (s *session) menuOutcome(res menu.Result, err error, path string) (code int, done bool) {
	switch {
	case err != nil:
		s.say("%s; %s not changed", s.esc(err.Error()), s.esc(path))
		return 125, true
	case res.Signal != nil:
		return s.abort(res.Signal), true
	case res.Cancelled:
		s.say("cancelled; %s not changed", s.esc(path))
		return 125, true
	}
	return 0, false
}

// cloneAnswer reads the Clone existing? answer: y/yes or n/no, any case.
func cloneAnswer(line string) (clone, ok bool) {
	a := strings.TrimSpace(line)
	switch {
	case strings.EqualFold(a, "y"), strings.EqualFold(a, "yes"):
		return true, true
	case strings.EqualFold(a, "n"), strings.EqualFold(a, "no"):
		return false, true
	}
	return false, false
}

// cloneRows sorts a copy of the candidates by profileId, then file name, and
// labels each by its escaped profileId; the file name is added to repeated ids.
func cloneRows(cands []profile.Candidate) (sorted []profile.Candidate, rows []string) {
	sorted = append([]profile.Candidate(nil), cands...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Profile.ID != sorted[j].Profile.ID {
			return sorted[i].Profile.ID < sorted[j].Profile.ID
		}
		return sorted[i].File < sorted[j].File
	})
	count := map[string]int{}
	for _, c := range sorted {
		count[c.Profile.ID]++
	}
	for _, c := range sorted {
		row := summary.Escape(c.Profile.ID)
		if count[c.Profile.ID] > 1 {
			row += " (" + summary.Escape(c.File) + ")"
		}
		rows = append(rows, row)
	}
	return sorted, rows
}
