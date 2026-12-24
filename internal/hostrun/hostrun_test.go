package hostrun

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/r4d01/masen/internal/menu"
	"github.com/r4d01/masen/internal/project"
	"github.com/r4d01/masen/internal/spec"
)

type env struct {
	home, proj, bin string
	d               deps
	out, errb       *bytes.Buffer
	runs            []runConfig
	edits           []editConfig
	imports         []editConfig
	importSrcs      []string
	overlay         []bool
	bwrap, masen    string
	environ         []string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e := &env{home: filepath.Join(base, "home"), bin: filepath.Join(base, "bin"), out: &bytes.Buffer{}, errb: &bytes.Buffer{}}
	e.proj = filepath.Join(e.home, "proj")
	for _, d := range []string{filepath.Join(e.home, ".config", "masen"), e.proj, e.bin} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	e.bwrap = filepath.Join(e.bin, "bwrap")
	e.masen = filepath.Join(e.bin, "masen")
	for _, f := range []string{e.bwrap, e.masen} {
		if err := os.WriteFile(f, []byte("x"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	e.environ = []string{"HOME=" + e.home, "PATH=/usr/bin"}
	vars := map[string]string{"HOME": e.home}
	e.d = deps{
		getenv:       func(k string) string { return vars[k] },
		environ:      func() []string { return e.environ },
		physicalCwd:  func() (string, error) { return e.proj, nil },
		executable:   func() (string, error) { return e.masen, nil },
		lookupBwrap:  func() (string, error) { return e.bwrap, nil },
		checkVersion: func(_ string, n bool) error { e.overlay = append(e.overlay, n); return nil },
		stdout:       e.out,
		stderr:       e.errb,
		run: func(c runConfig) int {
			e.runs = append(e.runs, c)
			closeFiles(c.Files)
			if c.Forward != nil {
				c.Forward.Close()
			}
			return 7
		},
		edit: func(c editConfig) int { e.edits = append(e.edits, c); return 9 },
		importProject: func(c editConfig, src string) int {
			e.imports = append(e.imports, c)
			e.importSrcs = append(e.importSrcs, src)
			return 8
		},
	}
	return e
}

// project file writes the project file of the working directory.
func (e *env) project(t *testing.T, body string) {
	t.Helper()
	p := filepath.Join(e.home, ".config", "masen", project.FileName(e.proj))
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (e *env) main(args ...string) int {
	return main(append([]string{"masen"}, args...), e.d)
}

func (e *env) wantErr(t *testing.T, code int, parts ...string) {
	t.Helper()
	if code != 125 {
		t.Fatalf("exit = %d, want 125; stderr:\n%s", code, e.errb)
	}
	for _, p := range parts {
		if !strings.Contains(e.errb.String(), p) {
			t.Errorf("stderr lacks %q:\n%s", p, e.errb)
		}
	}
	if len(e.runs) != 0 {
		t.Error("run was called")
	}
}

func TestHelp(t *testing.T) {
	for _, a := range []string{"-h", "--help"} {
		e := newEnv(t)
		if c := e.main(a); c != 0 {
			t.Errorf("%s exit = %d", a, c)
		}
		out := e.out.String()
		if !strings.HasPrefix(out, "First run in a directory without a project file:") || !strings.Contains(out, "usage: masen") || e.errb.Len() != 0 {
			t.Errorf("%s: stdout %q stderr %q", a, e.out, e.errb)
		}
	}
}

func TestUsageErrors(t *testing.T) {
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"--bogus", "x"}, "masen: unknown option --bogus. Try masen --help\n"},
		{[]string{"--mount", ".:ro", "--bogus", "x"}, "masen: unknown option --bogus. Try masen --help\n"},
		{[]string{"--mount", "bogus", "--bogus", "x"}, "masen: unknown option --bogus. Try masen --help\n"},
		{[]string{}, "masen: no program or project file here. Try masen --mount .:ro ls, masen --import SOURCE, or masen --help\n"},
		{[]string{"--mount", "", "x"}, "masen: --mount needs a path. Try masen --mount .:ro ls\n"},
		{[]string{"--mount"}, "masen: --mount needs a path. Try masen --mount .:ro ls\n"},
		{[]string{"--port", "", "x"}, "masen: --port needs a mapping such as --port 8080:3000. Try masen --help\n"},
		{[]string{"--port"}, "masen: --port needs a mapping such as --port 8080:3000. Try masen --help\n"},
	} {
		e := newEnv(t)
		if c := e.main(tt.args...); c != 125 || e.errb.String() != tt.want {
			t.Errorf("%q: exit %d, stderr %q, want %q", tt.args, c, e.errb, tt.want)
		}
	}
}

func TestProgramArgumentsAreNotOptions(t *testing.T) {
	e := newEnv(t)
	e.main("echo", "--mount", ".:ro")
	if len(e.runs) == 1 && !slices.Contains(e.runs[0].Argv, "echo") {
		t.Errorf("argv %q", e.runs[0].Argv)
	}
	if got := strings.Join(e.lastArgs(t), " "); got != "--mount .:ro" {
		t.Errorf("ran %q", got)
	}
}

func TestUsageMessagesAreInTheManual(t *testing.T) {
	page, err := os.ReadFile("../../manual/usage.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"masen: unknown option --bogus. Try masen --help",
		"masen: no program or project file here. Try masen --mount .:ro ls, masen --import SOURCE, or masen --help",
		"masen: --mount needs a path. Try masen --mount .:ro ls",
		"masen: --port needs a mapping such as --port 8080:3000",
		"masen: no program and no entrypoint in the project file. Try masen --edit to add entrypoints, or masen --help",
		"masen: --edit takes no other option except --workdir. Try masen --help",
	} {
		if !strings.Contains(string(page), want) {
			t.Errorf("manual/usage.md does not quote %q", want)
		}
	}
}

func TestRunReceivesCheckedConfig(t *testing.T) {
	e := newEnv(t)
	if c := e.main("true", "--mount"); c != 7 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
	if len(e.runs) != 1 {
		t.Fatalf("runs = %d", len(e.runs))
	}
	r := e.runs[0]
	if r.Bwrap != e.bwrap || r.Color {
		t.Errorf("config = %+v", r)
	}
	if n := len(r.Argv); n < 2 || r.Argv[n-2] != "true" || r.Argv[n-1] != "--mount" {
		t.Errorf("argv tail = %v", r.Argv)
	}
	if !strings.Contains(e.errb.String(), e.proj) || strings.Contains(e.errb.String(), "\x1b[") {
		t.Errorf("summary missing or coloured:\n%s", e.errb)
	}
	if len(e.overlay) != 1 || e.overlay[0] {
		t.Errorf("checkVersion overlay = %v", e.overlay)
	}
}

func TestRunRefusal(t *testing.T) {
	e := newEnv(t)
	e.d.physicalCwd = func() (string, error) { return e.home, nil }
	e.wantErr(t, e.main("true"), e.home, "working directory")
}

func TestMainFailEscapesError(t *testing.T) {
	e := newEnv(t)
	e.d.physicalCwd = func() (string, error) { return "", errors.New("bad \x1b[31m") }
	e.wantErr(t, e.main("true"), `masen: cannot find the working directory: bad \x1b[31m`+"\n")
	if strings.Contains(e.errb.String(), "\x1b") {
		t.Errorf("raw escape in %q", e.errb.String())
	}
}

func TestUnsafeCwd(t *testing.T) {
	for name, cwd := range map[string]func(e *env) string{
		"home":   func(e *env) string { return e.home },
		"parent": func(e *env) string { return filepath.Dir(e.home) },
	} {
		e := newEnv(t)
		c := cwd(e)
		e.d.physicalCwd = func() (string, error) { return c, nil }
		t.Run(name, func(t *testing.T) { e.wantErr(t, e.main("true"), "working directory") })
	}
	// physicalCwd resolves a symlink to $HOME. HOME itself can be a symlink.
	e := newEnv(t)
	l := filepath.Join(filepath.Dir(e.home), "homelink")
	if err := os.Symlink(e.home, l); err != nil {
		t.Fatal(err)
	}
	e.d.getenv = func(k string) string {
		if k == "HOME" {
			return l
		}
		return ""
	}
	e.d.physicalCwd = func() (string, error) { return e.home, nil }
	e.wantErr(t, e.main("true"), "working directory")
}

func TestReplaceableExecutables(t *testing.T) {
	for _, which := range []string{"bwrap", "masen"} {
		for name, setup := range map[string]func(e *env, t *testing.T) []string{
			"project": func(e *env, t *testing.T) []string { return nil },
			"project with .: ro": func(e *env, t *testing.T) []string {
				e.project(t, "mounts:\n  .: ro\n")
				return nil
			},
			"project with .: overlay": func(e *env, t *testing.T) []string {
				e.project(t, "mounts:\n  .: overlay\n")
				return nil
			},
			"project file rw mount": func(e *env, t *testing.T) []string {
				e.project(t, "mounts:\n  "+filepath.Join(e.home, "tools")+": rw\n")
				return nil
			},
			"cli rw mount": func(e *env, t *testing.T) []string {
				return []string{"--mount", filepath.Join(e.home, "tools") + ":rw"}
			},
		} {
			t.Run(which+"/"+name, func(t *testing.T) {
				e := newEnv(t)
				dir := e.proj
				if strings.Contains(name, "mount") {
					dir = filepath.Join(e.home, "tools")
					if err := os.MkdirAll(dir, 0o700); err != nil {
						t.Fatal(err)
					}
				}
				path := filepath.Join(dir, which)
				if err := os.WriteFile(path, []byte("x"), 0o700); err != nil {
					t.Fatal(err)
				}
				if which == "bwrap" {
					e.bwrap = path
				} else {
					e.masen = path
				}
				args := append(setup(e, t), "true")
				e.wantErr(t, e.main(args...), path, which)
			})
		}
	}
}

func TestDirMountsRoAllowed(t *testing.T) {
	e := newEnv(t)
	tools := filepath.Join(e.home, "tools")
	if err := os.MkdirAll(tools, 0o700); err != nil {
		t.Fatal(err)
	}
	e.bwrap = filepath.Join(tools, "bwrap")
	if err := os.WriteFile(e.bwrap, []byte("x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if c := e.main("--mount", tools+":ro", "true"); c != 7 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
}

func TestProjectDirOverlap(t *testing.T) {
	cfg := func(e *env) string { return filepath.Join(e.home, ".config") }
	e := newEnv(t)
	e.wantErr(t, e.main("--mount", cfg(e)+":rw", "true"), "config directory")
	e = newEnv(t)
	e.project(t, "mounts:\n  .: ro\n  "+cfg(e)+": rw\n")
	e.wantErr(t, e.main("true"), "config directory")
	e = newEnv(t)
	e.project(t, "mounts:\n  .: ro\n")
	e.wantErr(t, e.main("--mount", cfg(e)+":rw", "true"), "config directory")
	// ro and overlay are permitted.
	e = newEnv(t)
	if c := e.main("--mount", cfg(e)+":ro", "true"); c != 7 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
}

func TestMergeAndDuplicates(t *testing.T) {
	e := newEnv(t)
	a, b := filepath.Join(e.home, "a"), filepath.Join(e.home, "b")
	for _, d := range []string{a, b} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	e.project(t, "mounts:\n  "+a+": ro\n")
	if c := e.main("--mount", b+":rw", "true"); c != 7 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
	origin := map[string]spec.Origin{}
	for _, m := range e.runs[0].Spec.Mounts {
		origin[m.Dest] = m.Origin
	}
	if origin[a] != spec.OriginProject || origin[b] != spec.OriginCLI {
		t.Errorf("origins: %v %v", origin[a], origin[b])
	}
	e = newEnv(t)
	e.project(t, "mounts:\n  "+a+": ro\n")
	e.wantErr(t, e.main("--mount", a+":rw", "true"), a)
}

func TestOverlayNeeded(t *testing.T) {
	e := newEnv(t)
	dir := filepath.Join(e.home, "d")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if c := e.main("--mount", dir+":overlay", "true"); c != 7 || len(e.overlay) != 1 || !e.overlay[0] {
		t.Errorf("overlay mount: exit %d, overlay %v\n%s", c, e.overlay, e.errb)
	}
	e = newEnv(t)
	dir = filepath.Join(e.home, "d")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if c := e.main("--mount", dir+":overlay", "--mount", filepath.Join(dir, "sub")+":rw", "true"); c != 7 || !e.overlay[0] {
		t.Errorf("nested: exit %d, overlay %v\n%s", c, e.overlay, e.errb)
	}
	e = newEnv(t)
	e.project(t, "mounts:\n  .: overlay\n")
	if c := e.main("true"); c != 7 || !e.overlay[0] {
		t.Errorf(".: overlay: exit %d, overlay %v\n%s", c, e.overlay, e.errb)
	}
	e = newEnv(t)
	e.d.checkVersion = func(string, bool) error { return os.ErrInvalid }
	e.wantErr(t, e.main("true"), "invalid argument")
}

func TestBareIPv6Allow(t *testing.T) {
	e := newEnv(t)
	e.project(t, "allow: ['::1']\n")
	e.wantErr(t, e.main("true"), filepath.Join(e.home, ".config", "masen", project.FileName(e.proj)), "brackets")
}

func TestColor(t *testing.T) {
	e := newEnv(t)
	e.d.stderrIsTerminal = true
	e.main("true")
	if !strings.Contains(e.errb.String(), "\x1b[") {
		t.Error("no colour on a terminal")
	}
	e = newEnv(t)
	e.d.stderrIsTerminal = true
	e.d.getenv = func(k string) string {
		if k == "NO_COLOR" {
			return "1"
		}
		return e.home
	}
	e.main("true")
	if strings.Contains(e.errb.String(), "\x1b[") {
		t.Error("colour with NO_COLOR")
	}
}

func TestExclusiveUsageErrors(t *testing.T) {
	for _, tt := range []struct {
		args []string
		name string
	}{
		{[]string{"--edit", "--mount", "x"}, "edit"},
		{[]string{"--edit", "ls"}, "edit"},
		{[]string{"--import", "a.yaml.tmpl", "ls"}, "import"},
		{[]string{"--import=a.yaml.tmpl", "--mount=x"}, "import"},
		{[]string{"--mount", "x", "--import", "a.yaml.tmpl"}, "import"},
		{[]string{"--import", "a", "--import", "b"}, "import"},
		{[]string{"--import", "a", "--edit"}, "import"},
		{[]string{"--edit", "--import", "a"}, "edit"},
		{[]string{"--edit", "--port", "3000"}, "edit"},
		{[]string{"--port=3000", "--import", "a.yaml.tmpl"}, "import"},
	} {
		e := newEnv(t)
		e.wantErr(t, e.main(tt.args...), "masen: --"+tt.name+" takes no other option except --workdir. Try masen --help")
		if len(e.edits)+len(e.imports) != 0 {
			t.Errorf("%q reached a command", tt.args)
		}
	}
}

func TestDispatch(t *testing.T) {
	for _, name := range []string{"edit"} {
		e := newEnv(t)
		e.d.getenv = func(k string) string {
			if k == "HOME" {
				return e.home
			}
			return ""
		}
		e.d.lookupBwrap = func() (string, error) { t.Error("lookupBwrap called"); return "", nil }
		e.d.executable = func() (string, error) { t.Error("executable called"); return "", nil }
		if c := e.main("--" + name); c != 9 {
			t.Fatalf("%s: exit = %d; stderr:\n%s", name, c, e.errb)
		}
		want := editConfig{Home: e.home, Start: e.proj, Cwd: e.proj}
		got := e.edits
		if len(got) != 1 || got[0] != want || len(e.runs) != 0 {
			t.Errorf("%s: calls %+v, runs %d", name, got, len(e.runs))
		}
	}
	e := newEnv(t)
	if c := e.main("--import", "a.yaml.tmpl"); c != 8 || len(e.importSrcs) != 1 || e.importSrcs[0] != "a.yaml.tmpl" ||
		e.imports[0] != (editConfig{Home: e.home, Start: e.proj, Cwd: e.proj}) || len(e.edits) != 0 || len(e.runs) != 0 {
		t.Errorf("masen --import: exit %d, imports %+v, runs %d", c, e.imports, len(e.runs))
	}
	e = newEnv(t)
	if c := e.main("ls", "--import", "x"); c != 7 || len(e.imports) != 0 || len(e.runs) != 1 {
		t.Errorf("masen ls --import x: exit %d, imports %d, runs %d", c, len(e.imports), len(e.runs))
	}
	e = newEnv(t)
	if c := e.main("ls", "--edit"); c != 7 || len(e.edits) != 0 || len(e.runs) != 1 || e.runs[0].Argv[len(e.runs[0].Argv)-1] != "--edit" {
		t.Errorf("masen ls --edit: exit %d, edits %d, runs %+v", c, len(e.edits), e.runs)
	}
}

func TestRefusedDirs(t *testing.T) {
	for _, name := range []string{"edit", "import x"} {
		e := newEnv(t)
		e.d.getenv = func(k string) string {
			if k == "HOME" {
				return e.proj // the run rejects this directory as the current one
			}
			return ""
		}
		e.wantErr(t, e.main(strings.Fields("--"+name)...), "masen: does not run in "+e.proj+"; work in a directory below it\n")
		if len(e.edits)+len(e.imports) != 0 {
			t.Errorf("%s: reached the command", name)
		}
		e = newEnv(t)
		e.d.physicalCwd = func() (string, error) { return "/etc", nil }
		e.wantErr(t, e.main(strings.Fields("--"+name)...), "masen: does not run in /etc; work in a directory below it")
		e = newEnv(t)
		e.d.physicalCwd = func() (string, error) { return "/a\nb", nil }
		e.d.getenv = func(string) string { return "/a\nb" }
		e.wantErr(t, e.main(strings.Fields("--"+name)...), `masen: does not run in /a\x0ab; work`)
	}
}

func TestHelpListsCommands(t *testing.T) {
	for _, args := range [][]string{{"-h", "--edit"}, {"--edit", "-h"}, {"--import", "x", "-h"}, {"-h", "--import", "x"}} {
		e := newEnv(t)
		if c := e.main(args...); c != 0 || len(e.edits)+len(e.imports) != 0 {
			t.Errorf("%q exit = %d", args, c)
		}
		for _, w := range []string{"       masen --edit [--workdir PATH]\n", "       masen --import FILE.yaml.tmpl|https://URL.yaml.tmpl|DIRECTORY\n             [--workdir PATH]\n", "  --import SOURCE "} {
			if !strings.Contains(e.out.String(), w) || e.errb.Len() != 0 {
				t.Errorf("stdout %q stderr %q", e.out, e.errb)
			}
		}
	}
}

func freeTCPPort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
}

func TestPortsReachRun(t *testing.T) {
	host := freeTCPPort(t)
	e := newEnv(t)
	e.project(t, "ports:\n  - \""+freeTCPPort(t)+":3000\"\n")
	if c := e.main("--port", host+":4000", "true"); c != 7 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
	r := e.runs[0]
	if len(r.Spec.Ports) != 2 || r.Spec.Ports[0].SandboxPort != 3000 || r.Spec.Ports[1].SandboxPort != 4000 {
		t.Errorf("ports = %+v", r.Spec.Ports)
	}
	if r.Forward == nil {
		t.Error("no forwarder")
	}
	if !strings.Contains(e.errb.String(), "Ports:") {
		t.Errorf("summary lacks Ports:\n%s", e.errb)
	}
}

func TestPortInUseFailsBeforeSummary(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	host := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	e := newEnv(t)
	e.wantErr(t, e.main("--port", host+":3000", "true"), "address already in use")
	if len(e.runs) != 0 || strings.Contains(e.errb.String(), "Project file:") {
		t.Errorf("runs = %d; stderr:\n%s", len(e.runs), e.errb)
	}
}

const twoEntrypoints = `entrypoints:
  - name: one
    command: [echo, '1']
    description: first
  - name: two
    command: [echo, '2']
`

func (e *env) lastArgs(t *testing.T) []string {
	t.Helper()
	if len(e.runs) != 1 {
		t.Fatalf("runs = %d; stderr:\n%s", len(e.runs), e.errb)
	}
	a := e.runs[0].Argv
	return a[len(a)-2:]
}

func TestEntrypointByName(t *testing.T) {
	e := newEnv(t)
	e.project(t, twoEntrypoints)
	e.d.chooseEntry = func([]menu.Item) (int, error) { t.Error("menu shown"); return 0, nil }
	if c := e.main("--port", freeTCPPort(t)+":3000", "--entrypoint", "two"); c != 7 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
	if got := strings.Join(e.lastArgs(t), " "); got != "echo 2" {
		t.Errorf("ran %q", got)
	}
}

func TestEntrypointUnknown(t *testing.T) {
	e := newEnv(t)
	e.project(t, twoEntrypoints)
	e.wantErr(t, e.main("--entrypoint", "no\x1b"), `masen: no entrypoint "no\x1b" in the project file; entrypoints: one, two`)
}

func TestEntrypointNoProject(t *testing.T) {
	e := newEnv(t)
	e.wantErr(t, e.main("--entrypoint", "x"), "masen: --entrypoint x needs a project file, and there is none for this directory; create one with masen --import SOURCE")
}

func TestEntrypointNoEntrypoints(t *testing.T) {
	e := newEnv(t)
	e.project(t, "allow: [example.com]\n")
	e.wantErr(t, e.main("--entrypoint", "x"), "masen: --entrypoint x: the project file has no entrypoints; add them with masen --edit")
}

// manyEntrypoints is a project file with 12 entrypoints, e01 to e12.
func manyEntrypoints() string {
	var b strings.Builder
	b.WriteString("entrypoints:\n")
	for i := 1; i <= 12; i++ {
		fmt.Fprintf(&b, "  - name: e%02d\n    command: [echo]\n", i)
	}
	return b.String()
}

const firstTen = "e01, e02, e03, e04, e05, e06, e07, e08, e09, e10, and 2 more"

func TestEntrypointListsTenNames(t *testing.T) {
	e := newEnv(t)
	e.project(t, manyEntrypoints())
	e.wantErr(t, e.main("--entrypoint", "x"), "entrypoints: "+firstTen)
	if strings.Contains(e.errb.String(), "e11") {
		t.Errorf("lists more than 10 names:\n%s", e.errb)
	}
}

func TestEntrypointNoTerminalListsTenNames(t *testing.T) {
	e := newEnv(t)
	e.project(t, manyEntrypoints())
	e.d.stdinIsTerminal, e.d.stderrIsTerminal = false, false
	e.wantErr(t, e.main(), "entrypoints: "+firstTen)
}

func TestEntrypointSummaryShowsNameNotArguments(t *testing.T) {
	e := newEnv(t)
	e.project(t, "entrypoints:\n  - name: one\n    command: [echo, SECRETARG]\n")
	if c := e.main(); c != 7 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
	if !strings.Contains(e.errb.String(), "Entrypoint: one\n") || strings.Contains(e.errb.String(), "SECRETARG") {
		t.Errorf("summary:\n%s", e.errb)
	}
	e = newEnv(t)
	e.main("true")
	if strings.Contains(e.errb.String(), "Entrypoint:") {
		t.Errorf("a program of the command line has no entrypoint line:\n%s", e.errb)
	}
}

func TestEntrypointSingleRunsDirectly(t *testing.T) {
	e := newEnv(t)
	e.project(t, "entrypoints:\n  - name: one\n    command: [echo, '1']\n")
	e.d.chooseEntry = func([]menu.Item) (int, error) { t.Error("menu shown"); return 0, nil }
	if c := e.main(); c != 7 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
	if got := strings.Join(e.lastArgs(t), " "); got != "echo 1" {
		t.Errorf("ran %q", got)
	}
}

func TestEntrypointNone(t *testing.T) {
	e := newEnv(t)
	e.wantErr(t, e.main(), "masen: no program or project file here. Try masen --mount .:ro ls, masen --import SOURCE, or masen --help\n")
	e = newEnv(t)
	e.project(t, "allow: [a.example]\n")
	e.wantErr(t, e.main("--mount", "x"), "masen: no program and no entrypoint in the project file. Try masen --edit to add entrypoints, or masen --help\n")
}

func TestEntrypointMenu(t *testing.T) {
	e := newEnv(t)
	e.project(t, twoEntrypoints)
	e.d.stdinIsTerminal, e.d.stderrIsTerminal = true, true
	var items []menu.Item
	e.d.chooseEntry = func(i []menu.Item) (int, error) { items = i; return 1, nil }
	if c := e.main(); c != 7 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
	if got := strings.Join(e.lastArgs(t), " "); got != "echo 2" {
		t.Errorf("ran %q", got)
	}
	if len(items) != 2 || items[0] != (menu.Item{Name: "one", Description: "first"}) || items[1].Name != "two" {
		t.Errorf("items = %+v", items)
	}
}

func TestEntrypointMenuCancelled(t *testing.T) {
	e := newEnv(t)
	e.project(t, twoEntrypoints)
	e.d.stdinIsTerminal, e.d.stderrIsTerminal = true, true
	e.d.chooseEntry = func([]menu.Item) (int, error) { return 0, menu.ErrCancelled }
	e.wantErr(t, e.main(), "masen: no entrypoint chosen")
}

func TestEntrypointMenuInterrupted(t *testing.T) {
	e := newEnv(t)
	e.project(t, twoEntrypoints)
	e.d.stdinIsTerminal, e.d.stderrIsTerminal = true, true
	e.d.chooseEntry = func([]menu.Item) (int, error) { return 0, menu.Interrupted{Signal: syscall.SIGHUP} }
	var raised os.Signal
	e.d.endBySignal = func(s os.Signal) { raised = s }
	if c := e.main(); c != 129 {
		t.Errorf("exit = %d", c)
	}
	if raised != syscall.SIGHUP {
		t.Errorf("raised %v, want SIGHUP", raised)
	}
	if e.errb.Len() != 0 {
		t.Errorf("stderr: %s", e.errb)
	}
	if len(e.runs) != 0 {
		t.Error("a program ran")
	}
}

func TestEntrypointMenuNeedsTerminal(t *testing.T) {
	const want = "masen: choosing an entrypoint needs a terminal; use --entrypoint NAME or give a program; entrypoints: one, two"
	for _, term := range [][2]bool{{false, true}, {true, false}, {false, false}} {
		e := newEnv(t)
		e.project(t, twoEntrypoints)
		e.d.stdinIsTerminal, e.d.stderrIsTerminal = term[0], term[1]
		e.d.chooseEntry = func([]menu.Item) (int, error) { t.Error("menu shown"); return 0, nil }
		e.wantErr(t, e.main(), want)
	}
}

func TestProgramIgnoresEntrypoints(t *testing.T) {
	e := newEnv(t)
	e.project(t, twoEntrypoints)
	e.d.chooseEntry = func([]menu.Item) (int, error) { t.Error("menu shown"); return 0, nil }
	if c := e.main("echo", "--entrypoint", "two"); c != 7 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
	if got := strings.Join(e.runs[0].Argv[len(e.runs[0].Argv)-3:], " "); got != "echo --entrypoint two" {
		t.Errorf("ran %q", got)
	}
}

func TestEntrypointMenuDoesNotFit(t *testing.T) {
	e := newEnv(t)
	e.project(t, twoEntrypoints)
	e.d.stdinIsTerminal, e.d.stderrIsTerminal = true, true
	e.d.chooseEntry = func([]menu.Item) (int, error) { return 0, menu.ErrDoesNotFit }
	e.wantErr(t, e.main(), "masen: the entrypoint menu does not fit the terminal; use --entrypoint NAME or give a program\nEntrypoints: one, two\n")
	if strings.Contains(e.errb.String(), "To see all names") {
		t.Errorf("hint shown for a complete list:\n%s", e.errb)
	}
}

func TestEntrypointMenuRefusalListsTenNames(t *testing.T) {
	e := newEnv(t)
	var b strings.Builder
	b.WriteString("entrypoints:\n")
	for i := 1; i <= 24; i++ {
		fmt.Fprintf(&b, "  - name: run%02d\n    command: [echo, hi]\n", i)
	}
	e.project(t, b.String())
	e.d.stdinIsTerminal, e.d.stderrIsTerminal = true, true
	e.d.chooseEntry = func([]menu.Item) (int, error) { return 0, menu.ErrDoesNotFit }
	if got := e.main(); got != 125 {
		t.Errorf("exit code %d", got)
	}
	want := "Entrypoints: run01, run02, run03, run04, run05, run06, run07, run08, run09, run10, and 14 more\nTo see all names, run masen --inspect or masen --edit\n"
	if !strings.Contains(e.errb.String(), want) {
		t.Errorf("stderr lacks %q:\n%s", want, e.errb.String())
	}
	page, err := os.ReadFile("../../manual/entrypoints.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), strings.TrimSuffix(want, "\n")) {
		t.Errorf("manual/entrypoints.md does not quote %q", want)
	}
}

// A run with a broken project file prints the first error alone: one line and no
// hint.
func TestBrokenProjectPrintsOneLine(t *testing.T) {
	e := newEnv(t)
	e.project(t, "bogus: 1\n")
	e.wantErr(t, e.main("true"), "masen: "+filepath.Join(e.home, ".config", "masen", project.FileName(e.proj))+": ")
	if n := strings.Count(e.errb.String(), "\n"); n != 1 {
		t.Errorf("stderr has %d lines:\n%s", n, e.errb)
	}
}

// A relative entry and the absolute path of the same directory are duplicates at
// run, and also at save.
func TestRelativeAndAbsoluteDuplicate(t *testing.T) {
	e := newEnv(t)
	e.project(t, "mounts:\n  x: ro\n  "+filepath.Join(e.proj, "x")+": rw\n")
	e.wantErr(t, e.main("true"), "both resolve to "+filepath.Join(e.proj, "x"))
}

// twoErrors has a duplicate mount before an env name that masen sets itself.
// Build reaches the mounts first. Save and run must still report the same
// first error.
const twoErrors = "mounts:\n  x: ro\n  ./x: rw\nenv:\n  - HOME\n"

const twoErrorsFirst = "set by masen itself"

func TestRunReportsFirstProjectError(t *testing.T) {
	e := newEnv(t)
	e.project(t, twoErrors)
	e.wantErr(t, e.main("true"), twoErrorsFirst)
	if strings.Contains(e.errb.String(), "both resolve") {
		t.Errorf("run reported the duplicate first:\n%s", e.errb)
	}
}

// edit and import get the physical working directory, with the symlinks
// resolved.
func TestEditGetsPhysicalCwd(t *testing.T) {
	e := newEnv(t)
	phys := filepath.Join(e.home, "physical")
	e.d.physicalCwd = func() (string, error) { return phys, nil }
	e.main("--edit")
	e.main("--import", "x.yaml.tmpl")
	if len(e.edits) != 1 || e.edits[0].Cwd != phys || len(e.imports) != 1 || e.imports[0].Cwd != phys {
		t.Errorf("edits %+v, imports %+v, want Cwd %s", e.edits, e.imports, phys)
	}
}

// A check error of a found project file names the project file one time. Without a
// project file, or for a command line error, no project file path is named.
func TestRunCheckErrorNamesProject(t *testing.T) {
	e := newEnv(t)
	e.project(t, "env:\n  - HOME\n")
	path := filepath.Join(e.home, ".config", "masen", project.FileName(e.proj))
	e.wantErr(t, e.main("true"))
	want := "masen: " + path + ": env name \"HOME\" is set by masen itself and can't be listed in the project file\n"
	if got := e.errb.String(); got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}

	e = newEnv(t)
	cfg := filepath.Join(e.home, ".config")
	e.wantErr(t, e.main("--mount", cfg+":rw", "true"), "config directory")
	if strings.Contains(e.errb.String(), project.FileName(e.proj)) {
		t.Errorf("error names a project file that does not exist:\n%s", e.errb)
	}

	e = newEnv(t)
	e.project(t, "allow: [a.com]\n")
	e.wantErr(t, e.main("--port", "x", "true"))
	if strings.Contains(e.errb.String(), project.FileName(e.proj)) {
		t.Errorf("command line error names the project file:\n%s", e.errb)
	}
}

// profileErrorQuote returns the error line of a profile as manual/profiles.md
// quotes it, with a placeholder for the project file path.
func profileErrorQuote(t *testing.T) string {
	t.Helper()
	e := newEnv(t)
	c := profileCases[0]
	e.project(t, spareProject(c, false))
	e.wantErr(t, e.main("true"))
	return strings.Replace(e.profileLine(c), e.projectFile(), "/home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml", 1)
}

// manual/exit-codes.md and manual/import-edit.md quote the first-error
// messages and the advice for exit 125.
func TestProjectErrorMessagesAreQuoted(t *testing.T) {
	quotes := map[string][]string{
		"../../manual/import-edit.md": {`line 1: unknown project file field "bogus"; saved`},
		"../../manual/profiles.md":    {profileErrorQuote(t)},
		"../../manual/exit-codes.md": {
			"A script cannot use either the prefix or the exit code to identify the source of the failure with certainty.",
		},
	}
	for file, wants := range quotes {
		page, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(string(page), want) {
				t.Errorf("%s does not quote %q", file, want)
			}
		}
	}
}

func TestInspectShowsPlanWithoutRunning(t *testing.T) {
	e := newEnv(t)
	var body strings.Builder
	body.WriteString("ports: [\"18080:3000\"]\nentrypoints:\n")
	for i := 1; i <= 24; i++ {
		fmt.Fprintf(&body, "  - name: run%02d\n    command: [echo, secret-arg]\n", i)
	}
	e.project(t, body.String())
	e.d.lookupBwrap = func() (string, error) { t.Error("bwrap looked up"); return "", errors.New("no") }
	if c := e.main("--inspect", "--mount", "..:ro", "--port", "19090:4000"); c != 0 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
	out := e.errb.String()
	for _, want := range []string{"  run01  top level only\n", "  run24  top level only\n", "127.0.0.1:18080 -> sandbox 3000", "127.0.0.1:19090 -> sandbox 4000", "command line", "Working directory rw  " + e.proj + "  project file loaded\n", "No ports opened. No program started."} {
		if !strings.Contains(out, want) {
			t.Errorf("stderr lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "secret-arg") || strings.Contains(out, "and 14 more") {
		t.Errorf("stderr shows arguments or cuts names:\n%s", out)
	}
	if len(e.runs) != 0 || len(e.overlay) != 0 {
		t.Error("inspect ran or checked bwrap")
	}
}

func TestInspectKeepsOccupiedPortAndMarker(t *testing.T) {
	e := newEnv(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port
	marker := filepath.Join(e.proj, "marker")
	e.project(t, fmt.Sprintf("ports: [\"%d:3000\"]\nentrypoints:\n  - name: only\n    command: [touch, %s]\n", port, marker))
	if c := e.main("--inspect"); c != 0 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("marker created")
	}
	if !strings.Contains(e.errb.String(), "  only  top level only\n") {
		t.Errorf("stderr:\n%s", e.errb)
	}
}

func TestInspectWithoutProject(t *testing.T) {
	e := newEnv(t)
	if c := e.main("--inspect"); c != 0 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
	for _, want := range []string{"Working directory rw  " + e.proj + "  no project file, defaults apply\n", "Entrypoints: none"} {
		if !strings.Contains(e.errb.String(), want) {
			t.Errorf("stderr lacks %q:\n%s", want, e.errb)
		}
	}
}

func TestInspectRefusals(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--inspect", "true"}, "--inspect takes no program"},
		{[]string{"--inspect", "--entrypoint", "x"}, "--entrypoint x needs a project file"},
		{[]string{"--inspect", "--edit"}, "--edit takes no other option except --workdir"},
	} {
		e := newEnv(t)
		e.wantErr(t, e.main(tc.args...), tc.want)
	}
	e := newEnv(t)
	e.project(t, "mounts:\n  \"/x-${masen.Bad}\": ro\n")
	e.wantErr(t, e.main("--inspect"), "Bad")
}

func TestRunEndsWithLastLine(t *testing.T) {
	e := newEnv(t)
	e.project(t, "entrypoints:\n  - name: only\n    command: ['true']\n")
	e.main()
	if !strings.HasSuffix(e.errb.String(), "Working directory rw  "+e.proj+"  project file loaded  entrypoint only\n") {
		t.Errorf("stderr:\n%s", e.errb)
	}
}

func TestInspectMessagesAreInTheManual(t *testing.T) {
	page, err := os.ReadFile("../../manual/usage.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"masen: --inspect takes no program", "No ports opened. No program started."} {
		if !strings.Contains(string(page), want) {
			t.Errorf("manual/usage.md does not quote %q", want)
		}
	}
}

// profileFile has a top level, two profiles and three entrypoints. "web" uses
// no profile, "dev" uses both, and "api" uses one.
const profileFile = `
allow: [top.example.com]
env: [TOP_VAR]
mounts:
  top: ro
profiles:
  - name: creds
    allow: [creds.example.com]
    env: [CREDS_TOKEN]
    mounts:
      creds: ro
  - name: build
    mounts:
      build: rw
    ports: ["%s:3000"]
entrypoints:
  - name: web
    command: [echo, web]
  - name: dev
    command: [echo, dev]
    use: [creds, build]
  - name: api
    command: [echo, api]
    use: [creds]
`

// profileProject writes profileFile with the directories that it mounts.
func (e *env) profileProject(t *testing.T) {
	t.Helper()
	for _, d := range []string{"top", "creds", "build"} {
		if err := os.Mkdir(filepath.Join(e.proj, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	e.project(t, fmt.Sprintf(profileFile, freeTCPPort(t)))
}

// mountDests lists the mounts that a project file gave, as "/dir/origin".
func (e *env) mountDests(sp spec.Spec) []string {
	var out []string
	for _, m := range sp.Mounts {
		if m.Origin != spec.OriginDefault {
			out = append(out, strings.TrimPrefix(m.Dest, e.proj)+"/"+m.Origin.String())
		}
	}
	return out
}

func TestEntrypointGetsItsProfiles(t *testing.T) {
	e := newEnv(t)
	e.profileProject(t)
	if c := e.main("--entrypoint", "dev"); c != 7 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
	sp := e.runs[0].Spec
	got := strings.Join(e.mountDests(sp), " ")
	if !strings.Contains(got, "/top/top level") || !strings.Contains(got, "/creds/profile creds") || !strings.Contains(got, "/build/profile build") {
		t.Errorf("mounts: %s", got)
	}
	if len(sp.Ports) != 1 || sp.Ports[0].Origin != spec.ProfileOrigin("build") {
		t.Errorf("ports: %v", sp.Ports)
	}
	if len(sp.Allow) != 2 || len(sp.Unset) != 2 {
		t.Errorf("allow %v, unset %v", sp.Allow, sp.Unset)
	}
}

func TestProgramGetsOnlyTopLevel(t *testing.T) {
	e := newEnv(t)
	e.profileProject(t)
	if c := e.main("true"); c != 7 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
	sp := e.runs[0].Spec
	if got := strings.Join(e.mountDests(sp), " "); strings.Contains(got, "creds") || strings.Contains(got, "/build") || !strings.Contains(got, "/top/top level") {
		t.Errorf("mounts: %s", got)
	}
	if len(sp.Ports) != 0 || len(sp.Allow) != 1 {
		t.Errorf("ports %v, allow %v", sp.Ports, sp.Allow)
	}
}

func TestEntrypointWithoutUseGetsOnlyTopLevel(t *testing.T) {
	e := newEnv(t)
	e.profileProject(t)
	if c := e.main("--entrypoint", "web"); c != 7 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
	if got := strings.Join(e.mountDests(e.runs[0].Spec), " "); strings.Contains(got, "creds") {
		t.Errorf("mounts: %s", got)
	}
}

func TestInspectEntrypointPrintsRunSummary(t *testing.T) {
	e := newEnv(t)
	e.profileProject(t)
	e.main("--entrypoint", "api")
	runOut := e.errb.String()
	e.errb.Reset()
	runs := len(e.runs)
	e.d.lookupBwrap = func() (string, error) { t.Error("bwrap looked up"); return "", errors.New("no") }
	if c := e.main("--inspect", "--entrypoint", "api"); c != 0 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
	if e.errb.String() != runOut+"No ports opened. No program started.\n" {
		t.Errorf("inspect:\n%s\nrun:\n%s", e.errb, runOut)
	}
	for _, want := range []string{"  creds.example.com  profile creds\n", "CREDS_TOKEN (profile creds, unset)", "TOP_VAR (top level, unset)", "profile creds\n"} {
		if !strings.Contains(runOut, want) {
			t.Errorf("stderr lacks %q:\n%s", want, runOut)
		}
	}
	if len(e.runs) != runs {
		t.Error("inspect ran")
	}
}

func TestInspectListsUseOfEntrypoints(t *testing.T) {
	e := newEnv(t)
	e.profileProject(t)
	if c := e.main("--inspect"); c != 0 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
	for _, want := range []string{"  web  top level only\n", "  dev  uses creds, build\n", "  api  uses creds\n"} {
		if !strings.Contains(e.errb.String(), want) {
			t.Errorf("stderr lacks %q:\n%s", want, e.errb)
		}
	}
	if strings.Contains(e.errb.String(), "creds.example.com") {
		t.Errorf("top-level summary shows a profile grant:\n%s", e.errb)
	}
}

func TestInspectEntrypointUnknown(t *testing.T) {
	e := newEnv(t)
	e.profileProject(t)
	e.wantErr(t, e.main("--inspect", "--entrypoint", "nope"), `no entrypoint "nope" in the project file`)
}

func TestEntrypointErrorPrefixIsInTheManual(t *testing.T) {
	page, err := os.ReadFile("../../manual/profiles.md")
	if err != nil {
		t.Fatal(err)
	}
	e := newEnv(t)
	e.project(t, "mounts:\n  x: ro\nprofiles:\n  - name: git\n    mounts:\n      x: rw\nentrypoints:\n  - name: build\n    command: ['true']\n    use: [git]\n")
	e.wantErr(t, e.main("true"))
	line := strings.NewReplacer(e.projectFile(), "/home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml", e.proj, "/home/you/src/myproject").Replace(e.errb.String())
	if !strings.Contains(string(page), line) {
		t.Errorf("manual/profiles.md does not quote %q", line)
	}
}

func TestNullGrantItemIsInTheManual(t *testing.T) {
	page, err := os.ReadFile("../../manual/profiles.md")
	if err != nil {
		t.Fatal(err)
	}
	e := newEnv(t)
	e.project(t, "profiles:\n  - name: p\n    allow:\n      - a\n      -\n")
	e.wantErr(t, e.main("--inspect"), "masen: "+e.projectFile()+": line 5: null item in a grant list. Remove the item or quote the name\n")
	msg := "null item in a grant list. Remove the item or quote the name"
	if !strings.Contains(string(page), msg) {
		t.Errorf("manual/profiles.md does not quote %q", msg)
	}
}

func TestConflictInEntrypointRefusedBeforeRun(t *testing.T) {
	e := newEnv(t)
	e.project(t, "mounts:\n  /data: ro\nprofiles:\n  - name: wide\n    mounts:\n      /data: rw\nentrypoints:\n  - name: ok\n    command: ['true']\n  - name: bad\n    command: ['true']\n    use: [wide]\n")
	e.wantErr(t, e.main("true"))
	want := "masen: " + e.projectFile() + ": entrypoint bad: mount \"/data\" (top level, ro) and \"/data\" (profile wide, rw) both resolve to /data with different modes; use one mode\n"
	if got := e.errb.String(); got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
	if len(e.runs) != 0 {
		t.Error("ran")
	}
}

// projectFile returns the path of the project file of the working directory.
func (e *env) projectFile() string {
	return filepath.Join(e.home, ".config", "masen", project.FileName(e.proj))
}

// profileCase is an invalid value of a profile and the error that masen
// reports for it. In want, {home} stands for the home directory.
type profileCase struct {
	name, yaml, want string
}

var profileCases = []profileCase{
	{"reserved env name", "env: [HOME]", `env name "HOME" is set by masen itself and can't be listed in the project file`},
	{"bad port", `ports: ["::3000"]`, `port "::3000": not a port entry; write PORT, HOSTPORT:PORT or ADDRESS:HOSTPORT:PORT, for example 3000, 8080:3000, 127.0.0.1:8080:3000 or [::1]:8080:3000`},
	{"bad host", `allow: ["bad host"]`, `allow entry "bad host": invalid character ' ' in host (wildcards are not supported)`},
	{"refused mount", "mounts: {/proc: ro}", `mount "/proc" is refused (/proc): the sandbox has its own /proc`},
	{"config directory", "mounts: {~/.config: rw}", `{home}/.config: the rw mount {home}/.config overlaps the config directory {home}/.config/masen. Fix: mount ~/.config ro or overlay instead of rw`},
	{"bad mode", "mounts: {/a: bogus}", `mounts: "/a": unknown mount mode "bogus" (use hide, ro, overlay, rw or dev)`},
}

// profileLine returns the error line that a run prints for the case.
func (e *env) profileLine(c profileCase) string {
	return "masen: " + e.projectFile() + ": profile spare: " + strings.ReplaceAll(c.want, "{home}", e.home) + "\n"
}

// spareProject returns a project file with the profile "spare" and the
// entrypoint "go", which uses it only if used is true.
func spareProject(c profileCase, used bool) string {
	text := "profiles:\n  - name: spare\n    " + c.yaml + "\nentrypoints:\n  - name: go\n    command: ['true']\n"
	if used {
		text += "    use: [spare]\n"
	}
	return text
}

// An invalid value in a profile is an error of that profile, whether or not an
// entrypoint uses it. A run, --inspect and --entrypoint print the same line.
func TestProfileValuesAreCheckedAlone(t *testing.T) {
	for _, c := range profileCases {
		for _, used := range []bool{false, true} {
			for _, args := range [][]string{{"true"}, {"--inspect"}, {"--entrypoint", "go"}} {
				e := newEnv(t)
				e.project(t, spareProject(c, used))
				code := e.main(args...)
				if got, want := e.errb.String(), e.profileLine(c); code != 125 || got != want {
					t.Errorf("%s, used %v, %v: exit %d, stderr %q, want %q", c.name, used, args, code, got, want)
				}
				if len(e.runs) != 0 {
					t.Errorf("%s: ran", c.name)
				}
			}
		}
	}
}

// Two entries of one profile with different modes for one path are an error of
// that profile.
func TestProfileRefusesConflictInside(t *testing.T) {
	e := newEnv(t)
	e.project(t, "profiles:\n  - name: spare\n    mounts:\n      /a: ro\n      /a/: rw\n")
	e.wantErr(t, e.main("true"))
	want := "masen: " + e.projectFile() + ": profile spare: mount \"/a\" (profile spare, ro) and \"/a/\" (profile spare, rw) both resolve to /a with different modes; use one mode\n"
	if got := e.errb.String(); got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
}

// The first error stops the run, in this order: top level, profile, entrypoint.
func TestPrepareOrderIsTopProfileEntrypoint(t *testing.T) {
	const top = "env: [HOME]\n"
	const profile = "profiles:\n  - name: spare\n    allow: [\"bad host\"]\n"
	const entrypoint = "  - name: other\n    mounts: {/data: ro}\n  - name: third\n    mounts: {/data: rw}\nentrypoints:\n  - name: go\n    command: ['true']\n    use: [other, third]\n"
	for _, tc := range []struct{ name, text, want string }{
		{"all", top + profile + entrypoint, `env name "HOME"`},
		{"profile and entrypoint", profile + entrypoint, `profile spare: allow entry "bad host"`},
		{"entrypoint", "profiles:\n" + entrypoint, `entrypoint go: `},
	} {
		e := newEnv(t)
		e.project(t, tc.text)
		e.wantErr(t, e.main("true"))
		if got := e.errb.String(); !strings.HasPrefix(got, "masen: "+e.projectFile()+": "+tc.want) {
			t.Errorf("%s: stderr = %q, want it to start with %q", tc.name, got, tc.want)
		}
	}
}

const apartProject = "profiles:\n  - name: ro\n    mounts: {/data: ro}\n  - name: rw\n    mounts: {/data: rw}\nentrypoints:\n  - name: one\n    command: ['true']\n    use: [ro]\n  - name: two\n    command: ['true']\n    use: [rw]\n"

// Two valid profiles that conflict pass when they are used apart.
func TestProfilesThatConflictPassApart(t *testing.T) {
	e := newEnv(t)
	e.project(t, apartProject)
	if c := e.main("--inspect"); c != 0 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
}

// They fail with the name of the entrypoint that combines them.
func TestProfilesThatConflictFailTogether(t *testing.T) {
	e := newEnv(t)
	e.project(t, apartProject+"  - name: both\n    command: ['true']\n    use: [ro, rw]\n")
	e.wantErr(t, e.main("true"))
	want := "masen: " + e.projectFile() + ": entrypoint both: mount \"/data\" (profile ro, ro) and \"/data\" (profile rw, rw) both resolve to /data with different modes; use one mode\n"
	if got := e.errb.String(); got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
}

// A path that does not exist in a profile that the run does not use is not an
// error.
func TestUnusedProfileWithMissingPathDoesNotStopRun(t *testing.T) {
	e := newEnv(t)
	e.project(t, "profiles:\n  - name: spare\n    mounts: {~/missing: ro}\nentrypoints:\n  - name: go\n    command: ['true']\n")
	if c := e.main("--entrypoint", "go"); c != 7 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
}

// entrypointsFile returns a project file with n entrypoints, run01 and so on.
func entrypointsFile(n int) string {
	var b strings.Builder
	b.WriteString("entrypoints:\n")
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "  - name: run%02d\n    command: [echo, hi]\n", i)
	}
	return b.String()
}

func TestTruncatedListHintShownOnce(t *testing.T) {
	const hint = "To see all names, run masen --inspect or masen --edit"
	for _, tc := range []struct {
		name string
		n    int
		args []string
		term bool
		want int
	}{
		{"unknown name, 11", 11, []string{"--entrypoint", "nope"}, false, 1},
		{"unknown name, 10", 10, []string{"--entrypoint", "nope"}, false, 0},
		{"no terminal, 11", 11, nil, false, 1},
		{"no terminal, 10", 10, nil, false, 0},
		{"small terminal, 11", 11, nil, true, 1},
		{"small terminal, 10", 10, nil, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.project(t, entrypointsFile(tc.n))
			e.d.stdinIsTerminal, e.d.stderrIsTerminal = tc.term, tc.term
			e.d.chooseEntry = func([]menu.Item) (int, error) { return 0, menu.ErrDoesNotFit }
			e.wantErr(t, e.main(tc.args...))
			if got := strings.Count(e.errb.String(), hint); got != tc.want {
				t.Errorf("hint shown %d times, want %d:\n%s", got, tc.want, e.errb)
			}
		})
	}
}

const previewLabel = "Preview for masen PROGRAM (top level only).\n"

func TestInspectLabelAndNextCommand(t *testing.T) {
	e := newEnv(t)
	e.project(t, "entrypoints:\n  - name: a\n    command: [echo]\n  - name: b\n    command: [echo]\n")
	if c := e.main("--inspect"); c != 0 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
	out := e.errb.String()
	if !strings.HasPrefix(out, previewLabel) {
		t.Errorf("no label first:\n%s", out)
	}
	if !strings.HasSuffix(out, "  b  top level only\nTo preview an entrypoint, run masen --inspect --entrypoint NAME\nNo ports opened. No program started.\n") {
		t.Errorf("end of output:\n%s", out)
	}
}

func TestInspectOneEntrypointNamesItAndKeepsGrantsApart(t *testing.T) {
	e := newEnv(t)
	e.project(t, "profiles:\n  - name: wide\n    env: [WIDE_VAR]\n    allow: [wide.example.com]\nentrypoints:\n  - name: only\n    use: [wide]\n    command: [echo, secret-arg]\n")
	if c := e.main("--inspect"); c != 0 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
	out := e.errb.String()
	if !strings.Contains(out, "To preview an entrypoint, run masen --inspect --entrypoint only\n") {
		t.Errorf("next command:\n%s", out)
	}
	for _, bad := range []string{"wide.example.com", "WIDE_VAR", "secret-arg"} {
		if strings.Contains(out, bad) {
			t.Errorf("top-level preview shows %q:\n%s", bad, out)
		}
	}
	e.errb.Reset()
	if c := e.main("--inspect", "--entrypoint", "only"); c != 0 {
		t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
	}
	if out := e.errb.String(); !strings.Contains(out, "wide.example.com") || strings.Contains(out, "Preview for") || strings.Contains(out, "To preview") {
		t.Errorf("named inspection:\n%s", out)
	}
}

func TestInspectWithoutEntrypointsHasNoLabel(t *testing.T) {
	for _, body := range []string{"", "allow: [x.example.com]\n"} {
		e := newEnv(t)
		if body != "" {
			e.project(t, body)
		}
		if c := e.main("--inspect"); c != 0 {
			t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
		}
		if out := e.errb.String(); strings.Contains(out, "Preview for") || strings.Contains(out, "To preview") || !strings.HasSuffix(out, "Entrypoints: none\nNo ports opened. No program started.\n") {
			t.Errorf("stderr:\n%s", out)
		}
	}
}

func TestInspectHelpAndManualQuoteTheLines(t *testing.T) {
	e := newEnv(t)
	e.main("--help")
	if !strings.Contains(e.out.String()+e.errb.String(), "Without it, show what masen PROGRAM") {
		t.Errorf("help lacks the scope of --inspect:\n%s%s", e.out, e.errb)
	}
	page, err := os.ReadFile("../../manual/usage.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{strings.TrimSuffix(previewLabel, "\n"), "To preview an entrypoint, run masen --inspect --entrypoint NAME", "To preview an entrypoint with the same options, add --entrypoint NAME to your command"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("manual/usage.md does not quote %q", want)
		}
	}
}

// The preview hint keeps the options of the user: with --mount or --port it
// tells to add --entrypoint to the same command.
func TestInspectHintKeepsTemporaryGrants(t *testing.T) {
	spaced := filepath.Join(t.TempDir(), "a dir")
	if err := os.Mkdir(spaced, 0o755); err != nil {
		t.Fatal(err)
	}
	const (
		plain   = "To preview an entrypoint, run masen --inspect --entrypoint %s\n"
		options = "To preview an entrypoint with the same options, add --entrypoint %s to your command\n"
	)
	for _, tc := range []struct {
		name string
		args []string
		hint string
	}{
		{"no option", nil, plain},
		{"mount", []string{"--mount", "..:ro"}, options},
		{"mount with spaces", []string{"--mount", spaced + ":ro"}, options},
		{"port", []string{"--port", "18123:3000"}, options},
	} {
		for _, names := range []struct{ yaml, name string }{
			{"  - name: only\n    command: [echo, hi]\n", "only"},
			{"  - name: one\n    command: [echo, hi]\n  - name: two\n    command: [echo, hi]\n", "NAME"},
		} {
			t.Run(tc.name+" "+names.name, func(t *testing.T) {
				e := newEnv(t)
				e.project(t, "entrypoints:\n"+names.yaml)
				if c := e.main(append([]string{"--inspect"}, tc.args...)...); c != 0 {
					t.Fatalf("exit = %d; stderr:\n%s", c, e.errb)
				}
				if want := fmt.Sprintf(tc.hint, names.name); !strings.Contains(e.errb.String(), want) {
					t.Errorf("stderr lacks %q:\n%s", want, e.errb)
				}
			})
		}
	}
}
