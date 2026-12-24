package hostrun

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// workdirEnv makes the start directory the home directory. The working
// directory is "proj" below it.
func workdirEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.d.physicalCwd = func() (string, error) { return e.home, nil }
	if err := os.MkdirAll(filepath.Join(e.home, "data"), 0o700); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestWorkdirUsesTheDirectoryAndTheStartDirectory(t *testing.T) {
	e := workdirEnv(t)
	if code := e.main("--workdir", "proj", "--mount", "data", "true"); code != 7 {
		t.Fatalf("exit %d, stderr:\n%s", code, e.errb)
	}
	var work, data bool
	for _, m := range e.runs[0].Spec.Mounts {
		work = work || m.Dest == e.proj
		data = data || m.Dest == filepath.Join(e.home, "data")
	}
	if !work || !data {
		t.Errorf("working directory mounted: %v, start directory mount: %v", work, data)
	}
}

func TestWorkdirChecksApplyToTheWorkdir(t *testing.T) {
	e := workdirEnv(t)
	if err := os.Symlink(".", filepath.Join(e.proj, "up")); err != nil {
		t.Fatal(err)
	}
	e.wantErr(t, e.main("--workdir", "proj/up/..", "true"), "your home directory or contains it")
	e = workdirEnv(t)
	e.wantErr(t, e.main("--workdir", ".config/masen", "true"), "overlaps the config directory")
}

func TestWorkdirExecutableInsideIsRefused(t *testing.T) {
	e := workdirEnv(t)
	e.masen = filepath.Join(e.proj, "masen")
	if err := os.WriteFile(e.masen, []byte("x"), 0o700); err != nil {
		t.Fatal(err)
	}
	e.wantErr(t, e.main("--workdir", "proj", "true"), e.masen, "where the sandbox can replace it")
	e = workdirEnv(t)
	e.bwrap = filepath.Join(e.proj, "bwrap")
	if err := os.WriteFile(e.bwrap, []byte("x"), 0o700); err != nil {
		t.Fatal(err)
	}
	e.wantErr(t, e.main("--workdir", "proj", "true"), e.bwrap, "where the sandbox can replace it")
}

func TestWorkdirErrors(t *testing.T) {
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"--workdir", "", "true"}, "masen: --workdir needs a directory. Try masen --help\n"},
		{[]string{"--workdir"}, "masen: --workdir needs a directory. Try masen --help\n"},
		{[]string{"--workdir", "a", "--workdir", "b", "true"}, "masen: --workdir can be given only once. Try masen --help\n"},
		{[]string{"--workdir", "nope", "true"}, "masen: --workdir nope: "},
		{[]string{"--workdir", ".bashrc", "true"}, "masen: --workdir .bashrc is not a directory\n"},
	} {
		e := workdirEnv(t)
		if err := os.WriteFile(filepath.Join(e.home, ".bashrc"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if c := e.main(tt.args...); c != 125 || !strings.HasPrefix(e.errb.String(), tt.want) {
			t.Errorf("%q: exit %d, stderr %q, want %q", tt.args, c, e.errb, tt.want)
		}
	}
}

func TestWorkdirMessagesAreInTheManual(t *testing.T) {
	page, err := os.ReadFile("../../manual/usage.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"masen: --workdir needs a directory. Try masen --help",
		"masen: --workdir can be given only once. Try masen --help",
		"masen: --workdir nope: lstat /home/you/nope: no such file or directory",
		"masen: --workdir notes.txt is not a directory",
	} {
		if !strings.Contains(string(page), want) {
			t.Errorf("manual/usage.md does not quote %q", want)
		}
	}
}
