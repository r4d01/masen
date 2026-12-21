package bwrap

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/r4d01/masen/internal/spec"
)

// Lookup returns the resolved path of bwrap that it found on PATH.
func Lookup() (string, error) {
	p, err := exec.LookPath("bwrap")
	if err != nil {
		return "", fmt.Errorf("bubblewrap (bwrap) was not found on PATH: install it, for example with your package manager")
	}
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "", fmt.Errorf("cannot resolve %s: %v", p, err)
	}
	return r, nil
}

// NeedsOverlay reports whether any mount, with the self-binds, is an overlay
// of a directory.
func NeedsOverlay(s spec.Spec) bool {
	for _, m := range s.Mounts {
		if m.Mode == spec.ModeOverlay && m.Dir {
			return true
		}
	}
	return false
}

// Requirements for overlay.
const (
	minBwrap  = "0.11.0"
	minKernel = "5.11"
)

// CheckVersion verifies, when overlay is necessary, that the bubblewrap at path
// is version 0.11.0 or newer and is not setuid, and that the kernel is version
// 5.11 or newer. It does nothing when overlay is not necessary.
func CheckVersion(path string, needOverlay bool) error {
	if !needOverlay {
		return nil
	}
	out, err := exec.Command(path, "--version").Output()
	if err != nil {
		return fmt.Errorf("cannot run %s --version: %v", path, err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	rel, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return fmt.Errorf("cannot read the kernel version: %v", err)
	}
	return verify(path, string(out), fi.Mode(), strings.TrimSpace(string(rel)))
}

// verify applies the overlay requirements to what CheckVersion collected.
func verify(path, versionOut string, mode os.FileMode, kernel string) error {
	v, err := parseBwrapVersion(versionOut)
	if err != nil {
		return err
	}
	if less(v, mustParse(minBwrap)) {
		return fmt.Errorf("overlay needs bubblewrap %s or newer, but %s is %s: update bubblewrap or use another mode", minBwrap, path, fmtVer(v))
	}
	if mode&os.ModeSetuid != 0 {
		return fmt.Errorf("overlay needs a non-setuid bubblewrap, but %s has the setuid bit: use an unprivileged bubblewrap or another mode", path)
	}
	k, err := parseKernel(kernel)
	if err != nil {
		return err
	}
	if less(k, mustParse(minKernel)) {
		return fmt.Errorf("overlay needs Linux %s or newer, but this kernel is %s: update the kernel or use another mode", minKernel, kernel)
	}
	return nil
}

type version [3]int

func less(a, b version) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

func fmtVer(v version) string { return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2]) }

// mustParse parses a version constant of this package. It panics when the
// constant is not correct, so call it only with constants.
func mustParse(s string) version {
	v, ok := parseNumbers(s)
	if !ok {
		panic("bwrap: bad version constant " + strconv.Quote(s))
	}
	return v
}

var numbers = regexp.MustCompile(`^(\d+)\.(\d+)(?:\.(\d+))?`)

func parseNumbers(s string) (version, bool) {
	m := numbers.FindStringSubmatch(s)
	if m == nil {
		return version{}, false
	}
	var v version
	for i := 0; i < 3; i++ {
		if m[i+1] != "" {
			n, err := strconv.Atoi(m[i+1])
			if err != nil {
				return version{}, false
			}
			v[i] = n
		}
	}
	return v, true
}

// parseBwrapVersion reads the output of `bwrap --version`: "bubblewrap X.Y.Z".
func parseBwrapVersion(out string) (version, error) {
	f := strings.Fields(out)
	if len(f) >= 2 && f[0] == "bubblewrap" {
		if v, ok := parseNumbers(f[1]); ok {
			return v, nil
		}
	}
	return version{}, fmt.Errorf("cannot read the bubblewrap version from %q (expected \"bubblewrap X.Y.Z\")", strings.TrimSpace(out))
}

// parseKernel reads a release such as "6.18.50+rpt-rpi-v8".
func parseKernel(rel string) (version, error) {
	if v, ok := parseNumbers(rel); ok {
		return v, nil
	}
	return version{}, fmt.Errorf("cannot read the kernel version from %q", rel)
}
