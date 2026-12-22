//go:build e2e

// Package e2e runs the built masen binary against real bubblewrap sandboxes.
package e2e

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/r4d01/masen/internal/project"
)

var (
	masenBin string // the built binary, outside each test project
	bwrapBin string // the real bubblewrap
)

const runTimeout = 60 * time.Second

func TestMain(m *testing.M) { os.Exit(testMain(m)) }

func testMain(m *testing.M) int {
	// The background job test starts the test binary again as a helper. The
	// parent already built masen and checked bwrap, so the helper skips both.
	if os.Getenv(backgroundHelperEnv) != "" {
		return m.Run()
	}
	var err error
	if bwrapBin, err = exec.LookPath("bwrap"); err != nil {
		fmt.Fprintln(os.Stderr, "e2e: bwrap not found on PATH: install bubblewrap to run the end-to-end tests")
		return 1
	}
	probe := exec.Command(bwrapBin, "--unshare-all", "--ro-bind", "/", "/", "true")
	if out, err := probe.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "e2e: bubblewrap cannot create a sandbox (%v): %s\n"+
			"Unprivileged user namespaces are needed. On Ubuntu 24.04 and newer, run: "+
			"sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0\n", err, out)
		return 1
	}
	dir, err := os.MkdirTemp("", "masen-e2e-bin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e:", err)
		return 1
	}
	defer os.RemoveAll(dir)
	masenBin = filepath.Join(dir, "masen")
	build := exec.Command("go", "build", "-trimpath", "-o", masenBin, "./cmd/masen")
	build.Dir = ".."
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "e2e: building masen failed: %v\n%s", err, out)
		return 1
	}
	return m.Run()
}

// testEnv is a temporary HOME. It has a config directory and a working directory.
type testEnv struct {
	Home      string
	WorkDir   string
	ConfigDir string
}

func newEnv(t *testing.T) *testEnv {
	t.Helper()
	// Use EvalSymlinks because masen uses physical paths.
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e := &testEnv{Home: filepath.Join(base, "home")}
	e.WorkDir = filepath.Join(e.Home, "project")
	e.ConfigDir = filepath.Join(e.Home, ".config", "masen")
	for _, d := range []string{e.Home, filepath.Join(e.Home, ".config"), e.ConfigDir, e.WorkDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

// projectPath is the project file of the working directory.
func (e *testEnv) projectPath() string {
	return filepath.Join(e.ConfigDir, project.FileName(e.WorkDir))
}

// writeProject writes the project file of the working directory with mode 0600.
func (e *testEnv) writeProject(t *testing.T, yaml string) {
	t.Helper()
	if err := os.WriteFile(e.projectPath(), []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
}

type result struct {
	Code           int
	Stdout, Stderr string
}

// runOpts changes one masen run.
type runOpts struct {
	PathPrefix string   // directories to put before the usual PATH
	Stdin      *os.File // replaces the default (no input)
	Stdout     *os.File // replaces the default (captured)
	Stderr     *os.File // replaces the default (captured)
}

// run runs masen in the working directory with a clean environment.
func run(t *testing.T, e *testEnv, args ...string) result {
	t.Helper()
	return runOptsIn(t, e, runOpts{}, args...)
}

func runOptsIn(t *testing.T, e *testEnv, o runOpts, args ...string) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, masenBin, args...)
	cmd.Dir = e.WorkDir
	path := os.Getenv("PATH")
	if o.PathPrefix != "" {
		path = o.PathPrefix + ":" + path
	}
	cmd.Env = []string{"HOME=" + e.Home, "PATH=" + path, "NO_COLOR=1"}
	var so, se bytes.Buffer
	cmd.Stdin = o.Stdin
	if o.Stdout != nil {
		cmd.Stdout = o.Stdout
	} else {
		cmd.Stdout = &so
	}
	if o.Stderr != nil {
		cmd.Stderr = o.Stderr
	} else {
		cmd.Stderr = &se
	}
	err := cmd.Run()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("running masen: %v", err)
		}
		code = ee.ExitCode()
	}
	if ctx.Err() != nil {
		t.Fatalf("masen %v timed out after %v\nstderr: %s", args, runTimeout, se.String())
	}
	return result{Code: code, Stdout: so.String(), Stderr: se.String()}
}

// listing returns a sorted description of each entry below dir. It has the path, the mode,
// the size and, for symlinks, the target.
func listing(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		line := fmt.Sprintf("%s %v %d", rel, info.Mode(), info.Size())
		if info.Mode()&os.ModeSymlink != 0 {
			target, _ := os.Readlink(p)
			line += " -> " + target
		}
		out = append(out, line)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

// sameListing fails when the listing of dir is not the same as before.
func sameListing(t *testing.T, dir string, before []string) {
	t.Helper()
	after := listing(t, dir)
	if strings.Join(before, "\n") != strings.Join(after, "\n") {
		t.Errorf("host directory %s changed:\nbefore:\n%s\nafter:\n%s", dir, strings.Join(before, "\n"), strings.Join(after, "\n"))
	}
}

var versionRE = regexp.MustCompile(`(\d+)\.(\d+)\.(\d+)`)

// needOverlay skips the test when bubblewrap is older than 0.11.0.
func needOverlay(t *testing.T) {
	t.Helper()
	out, err := exec.Command(bwrapBin, "--version").Output()
	if err != nil {
		t.Fatalf("bwrap --version: %v", err)
	}
	m := versionRE.FindStringSubmatch(string(out))
	if m == nil {
		t.Fatalf("cannot read the bwrap version from %q", out)
	}
	maj, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	if maj == 0 && min < 11 {
		t.Skipf("overlay needs bubblewrap 0.11.0 or newer, found %s", strings.TrimSpace(string(out)))
	}
}

// openPTY opens a pseudo-terminal pair. The slave blocks. The master does not
// block in the kernel, so a Close of the master ends a read that waits in
// another goroutine, and the master really closes. The caller closes both.
func openPTY(t *testing.T) (master, slave *os.File) {
	t.Helper()
	mfd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		t.Fatalf("open /dev/ptmx: %v", err)
	}
	master = os.NewFile(uintptr(mfd), "ptmx")
	if err := unix.IoctlSetPointerInt(mfd, unix.TIOCSPTLCK, 0); err != nil {
		master.Close()
		t.Fatal(err)
	}
	n, err := unix.IoctlGetInt(mfd, unix.TIOCGPTN)
	if err != nil {
		master.Close()
		t.Fatal(err)
	}
	slave, err = os.OpenFile("/dev/pts/"+strconv.Itoa(n), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		master.Close()
		t.Fatal(err)
	}
	return master, slave
}

// withPTY opens a pseudo-terminal and calls fn with its slave side. A
// goroutine reads all data from the master side. It returns what the master read.
func withPTY(t *testing.T, fn func(slave *os.File)) string {
	t.Helper()
	master, slave := openPTY(t)
	defer master.Close()
	defer slave.Close()
	var buf bytes.Buffer
	done := make(chan struct{})
	go func() {
		defer close(done)
		io.Copy(&buf, master) // ends with EIO when the slave side closes
	}()
	fn(slave)
	slave.Close()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		// Closing the master ends io.Copy. Wait for it, so that the test never reads
		// buf while the copier can write to it.
		master.Close()
		<-done
	}
	return buf.String()
}
