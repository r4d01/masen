package hostrun

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/r4d01/masen/internal/profile"
	"github.com/r4d01/masen/internal/source"
	"github.com/r4d01/masen/internal/summary"
)

// importProfile runs masen --import and returns the exit code of masen.
func importProfile(cfg editConfig, src string) int {
	return importWith(cfg, src, defaultEditEnv())
}

// importWith does these steps in this order, before it catches the signals:
// it checks the source, checks the current folder, reads the template and
// adds the first line. Until the text is ready, nothing exists that needs
// cleaning up. Then it gives the text to the editing session that --edit also
// uses.
// If the source is a folder, the text is the text of its profile. It reads
// the profile with the checks of a run.
func importWith(cfg editConfig, src string, env editEnv) int {
	folder := isFolder(src)
	if !folder {
		if missingFolder(src) {
			return failf(env.stderr, "%s does not exist; --import needs a .yaml.tmpl template file, an https:// URL or a folder that has a profile", summary.Escape(src))
		}
		if err := source.Check(src); err != nil {
			return failf(env.stderr, "%s", summary.Escape(err.Error()))
		}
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
	var template []byte
	if folder {
		template, err = folderProfile(cfg.Home, src)
		if err != nil {
			return failf(env.stderr, "%s", summary.Escape(err.Error()))
		}
	} else {
		template, err = env.readSource(src)
	}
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

// isFolder tells whether src is a folder. A source with "://" is a URL. A
// name that ends in .yaml.tmpl is always a template.
func isFolder(src string) bool {
	if strings.Contains(src, "://") || strings.HasSuffix(src, ".yaml.tmpl") {
		return false
	}
	info, err := os.Stat(src)
	return err == nil && info.IsDir()
}

// missingFolder tells whether src is a local name that does not exist and
// is not a template name. Such a name can be a folder that the user
// mistyped.
func missingFolder(src string) bool {
	if strings.Contains(src, "://") || strings.HasSuffix(src, ".yaml.tmpl") {
		return false
	}
	_, err := os.Stat(src)
	return errors.Is(err, os.ErrNotExist)
}

// folderProfile returns the text of the profile of the folder dir. The file
// checks are the checks of a run. A folder without a profile is an error.
func folderProfile(home, dir string) ([]byte, error) {
	abs, err := filepath.Abs(dir)
	if err == nil {
		abs, err = filepath.EvalSymlinks(abs)
	}
	if err != nil {
		return nil, err
	}
	orig, err := profile.ReadForEdit(home, abs)
	if err != nil {
		return nil, err
	}
	if !orig.Exists {
		return nil, fmt.Errorf("%s has no masen profile; --import needs a folder that has one", abs)
	}
	return orig.Data, nil
}
