//go:build integration

package hostrun

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/r4d01/masen/internal/profile"
)

func createFixture(t *testing.T) (home, cwd string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home = filepath.Join(base, "home")
	cwd = filepath.Join(home, "proj")
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		t.Fatal(err)
	}
	return home, cwd
}

func realCreate(home, cwd string) (int, string, string) {
	var o, e bytes.Buffer
	env := defaultCreateEnv()
	env.stdout, env.stderr = &o, &e
	code := createWith(editConfig{Home: home, Cwd: cwd}, env)
	return code, o.String(), e.String()
}

func TestCreateWritesTemplate(t *testing.T) {
	for _, umask := range []int{0o022, 0o002} {
		old := syscall.Umask(umask)
		home, cwd := createFixture(t)
		code, out, errOut := realCreate(home, cwd)
		syscall.Umask(old)
		path, _ := profile.Path(home, cwd)
		if code != 0 || out != path+"\n" || errOut != "" {
			t.Fatalf("umask %o: %d %q %q", umask, code, out, errOut)
		}
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, profile.Template(cwd)) {
			t.Errorf("umask %o: bytes differ (%v)", umask, err)
		}
		modeIs(t, path, 0o600)
		modeIs(t, filepath.Join(home, ".config"), 0o700)
		modeIs(t, filepath.Join(home, ".config", "masen"), 0o700)
	}
}

func modeIs(t *testing.T, p string, want os.FileMode) {
	t.Helper()
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != want {
		t.Errorf("%s mode %o, want %o", p, fi.Mode().Perm(), want)
	}
}

func TestCreateRefusesExisting(t *testing.T) {
	for name, text := range map[string]string{
		"valid":   "profileId: " + `"x"` + "\n",
		"no id":   "allow:\n  - example.com\n",
		"invalid": "bogus: 1\n",
	} {
		home, cwd := createFixture(t)
		path, _ := profile.Path(home, cwd)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		code, out, errOut := realCreate(home, cwd)
		if code != 125 || out != "" || !strings.Contains(errOut, "already exists; edit it with masen --edit, or overwrite it with masen --init") {
			t.Errorf("%s: %d %q %q", name, code, out, errOut)
		}
		if got, _ := os.ReadFile(path); string(got) != text {
			t.Errorf("%s: file changed", name)
		}
	}
}

func TestCreateRefusedFolder(t *testing.T) {
	home, cwd := createFixture(t)
	dir := filepath.Join(home, ".config", "masen")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o770); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := realCreate(home, cwd)
	if code != 125 || out != "" || !strings.Contains(errOut, "Fix:") {
		t.Errorf("%d %q %q", code, out, errOut)
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 0 {
		t.Errorf("folder not empty: %v", ents)
	}
}
