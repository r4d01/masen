package hostrun

import (
	"bytes"
	"errors"
	"testing"

	"github.com/r4d01/masen/internal/profile"
)

func runCreate(env createEnv) (code int, out, errOut string) {
	var o, e bytes.Buffer
	env.stdout, env.stderr = &o, &e
	code = createWith(editConfig{Home: "/h", Cwd: "/h/p"}, env)
	return code, o.String(), e.String()
}

const existsMsg = "masen: /h/.config/masen/x.yaml already exists; edit it with masen --edit, or overwrite it with masen --init\n"

func TestCreateSuccess(t *testing.T) {
	var saved []byte
	code, out, errOut := runCreate(createEnv{
		readForEdit: func(string, string) (profile.Original, error) {
			return profile.Original{Path: "/h/.config/masen/x.yaml"}, nil
		},
		save: func(_ string, _ profile.Original, d []byte) error { saved = d; return nil },
	})
	if code != 0 || out != "/h/.config/masen/x.yaml\n" || errOut != "" {
		t.Errorf("got %d %q %q", code, out, errOut)
	}
	if !bytes.Equal(saved, profile.Template("/h/p")) {
		t.Error("saved bytes are not the template")
	}
}

func TestCreateExists(t *testing.T) {
	code, out, errOut := runCreate(createEnv{
		readForEdit: func(string, string) (profile.Original, error) {
			return profile.Original{Path: "/h/.config/masen/x.yaml", Exists: true}, nil
		},
		save: func(string, profile.Original, []byte) error { t.Error("save called"); return nil },
	})
	if code != 125 || out != "" || errOut != existsMsg {
		t.Errorf("got %d %q %q", code, out, errOut)
	}
}

func TestCreateConflict(t *testing.T) {
	code, out, errOut := runCreate(createEnv{
		readForEdit: func(string, string) (profile.Original, error) {
			return profile.Original{Path: "/h/.config/masen/x.yaml"}, nil
		},
		save: func(string, profile.Original, []byte) error {
			return &profile.Conflict{Path: "/h/.config/masen/x.yaml"}
		},
	})
	if code != 125 || out != "" || errOut != existsMsg {
		t.Errorf("got %d %q %q", code, out, errOut)
	}
}

func TestCreateErrors(t *testing.T) {
	code, out, errOut := runCreate(createEnv{
		readForEdit: func(string, string) (profile.Original, error) {
			return profile.Original{}, &profile.Refusal{Path: "/a\x1bb", Problem: "bad", Fix: "fix it"}
		},
	})
	if code != 125 || out != "" || errOut != "masen: /a\\x1bb: bad. Fix: fix it\n" {
		t.Errorf("refusal: %d %q %q", code, out, errOut)
	}
	code, out, errOut = runCreate(createEnv{
		readForEdit: func(string, string) (profile.Original, error) { return profile.Original{Path: "/p"}, nil },
		save:        func(string, profile.Original, []byte) error { return errors.New("disk full") },
	})
	if code != 125 || out != "" || errOut != "masen: disk full\n" {
		t.Errorf("save error: %d %q %q", code, out, errOut)
	}
}
