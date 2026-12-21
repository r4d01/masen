package hostrun

import (
	"github.com/r4d01/masen/internal/profile"
	"github.com/r4d01/masen/internal/source"
	"github.com/r4d01/masen/internal/summary"
)

// importProfile runs masen --import and returns masen's exit code.
func importProfile(cfg editConfig, src string) int {
	return importWith(cfg, src, defaultEditEnv())
}

// importWith checks the source's name and the folder, reads the template and
// adds the first line, in that order, before the signals are caught: until the
// text is ready nothing exists that needs cleaning up. Then it hands the text to the
// editing session shared with --edit.
func importWith(cfg editConfig, src string, env editEnv) int {
	if err := source.Check(src); err != nil {
		return failf(env.stderr, "%s", summary.Escape(err.Error()))
	}
	orig, err := profile.ReadForEdit(cfg.Home, cfg.Cwd)
	if err != nil {
		return failf(env.stderr, "%s", summary.Escape(err.Error()))
	}
	if orig.Exists {
		return failf(env.stderr, "%s already exists; edit it with masen --edit, or remove it to import again", summary.Escape(orig.Path))
	}
	if err := profile.CheckOverlap(cfg.Home, cfg.Cwd, nil); err != nil {
		return failf(env.stderr, "%s", summary.Escape(err.Error()))
	}
	template, err := env.readSource(src)
	if err != nil {
		return failf(env.stderr, "cannot read %s: %s; %s not created", summary.Escape(src), summary.Escape(err.Error()), summary.Escape(orig.Path))
	}
	text, err := profile.ImportText(template, cfg.Cwd)
	if err != nil {
		return failf(env.stderr, "%s", summary.Escape(err.Error()))
	}
	s, stop := newSession(cfg, env, orig)
	defer stop()
	s.imported = true
	return s.edit(text)
}
