package hostrun

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/r4d01/masen/internal/project"
	"github.com/r4d01/masen/internal/source"
	"github.com/r4d01/masen/internal/summary"
)

// importProject runs masen --import and returns the exit code of masen.
func importProject(cfg editConfig, src string) int {
	return importWith(cfg, src, defaultEditEnv())
}

// importWith does these steps in this order, before it catches the signals:
// it checks the source, checks the working directory, reads the template and
// adds the first line. Until the text is ready, nothing exists that needs
// cleaning up. Then it gives the text to the editing session that --edit also
// uses.
// If the source is a directory, the text is the text of its project file. It reads
// the project file with the checks of a run.
func importWith(cfg editConfig, src string, env editEnv) int {
	directory := isDir(src)
	if !directory {
		if missingDir(src) {
			return failf(env.stderr, "%s does not exist; --import needs a .yaml.tmpl template file, an https:// URL or a directory that has a project file", summary.Escape(src))
		}
		if err := source.Check(src); err != nil {
			return failf(env.stderr, "%s", summary.Escape(err.Error()))
		}
	}
	orig, err := project.ReadForEdit(cfg.Home, cfg.Cwd)
	if err != nil {
		return failf(env.stderr, "%s", summary.Escape(err.Error()))
	}
	if orig.Exists {
		return failf(env.stderr, "%s already exists; edit it with masen --edit, or remove it to import again", summary.Escape(orig.Path))
	}
	if err := project.CheckOverlap(cfg.Home, cfg.Cwd, nil); err != nil {
		return failf(env.stderr, "%s", summary.Escape(err.Error()))
	}
	var template []byte
	if directory {
		template, err = dirProject(cfg.Home, src)
		if err != nil {
			return failf(env.stderr, "%s", summary.Escape(err.Error()))
		}
	} else {
		template, err = env.readSource(src)
	}
	if err != nil {
		return failf(env.stderr, "cannot read %s: %s; %s not created", summary.Escape(src), summary.Escape(err.Error()), summary.Escape(orig.Path))
	}
	text, err := project.ImportText(template, cfg.Cwd)
	if err != nil {
		return failf(env.stderr, "%s", summary.Escape(err.Error()))
	}
	s, stop := newSession(cfg, env, orig)
	defer stop()
	s.imported = true
	return s.edit(text)
}

// isDir tells whether src is a directory. A source with "://" is a URL. A
// name that ends in .yaml.tmpl is always a template.
func isDir(src string) bool {
	if strings.Contains(src, "://") || strings.HasSuffix(src, ".yaml.tmpl") {
		return false
	}
	info, err := os.Stat(src)
	return err == nil && info.IsDir()
}

// missingDir tells whether src is a local name that does not exist and
// is not a template name. Such a name can be a directory that the user
// mistyped.
func missingDir(src string) bool {
	if strings.Contains(src, "://") || strings.HasSuffix(src, ".yaml.tmpl") {
		return false
	}
	_, err := os.Stat(src)
	return errors.Is(err, os.ErrNotExist)
}

// dirProject returns the text of the project file of the directory dir. The file
// checks are the checks of a run. A directory without a project file is an error.
func dirProject(home, dir string) ([]byte, error) {
	abs, err := filepath.Abs(dir)
	if err == nil {
		abs, err = filepath.EvalSymlinks(abs)
	}
	if err != nil {
		return nil, err
	}
	orig, err := project.ReadForEdit(home, abs)
	if err != nil {
		return nil, err
	}
	if !orig.Exists {
		return nil, fmt.Errorf("%s has no masen project file; --import needs a directory that has one", abs)
	}
	return orig.Data, nil
}
