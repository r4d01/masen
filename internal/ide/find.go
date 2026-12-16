// Package ide links Claude Code in the sandbox to the VS Code window of the
// current folder. Find reads the lock files of Claude Code's VS Code extension
// once at start; Link connects the sandbox's connections to the one host port
// that Find chose.
package ide

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

const (
	maxLockSize = 64 << 10
	minPort     = 10000
	maxPort     = 65535
)

// Lock is the chosen VS Code window.
type Lock struct {
	Dir  string // the lock folder
	Path string // the lock file
	Port uint16
}

// Dir returns the folder that holds the lock files.
func Dir(home string) string {
	return filepath.Join(home, ".claude", "ide")
}

// Find picks the running VS Code window whose workspace contains the physical
// current folder cwd. It never writes, and every unusable file is skipped.
func Find(home, cwd string) (Lock, bool) {
	return find(Dir(home), cwd, alive)
}

// alive reports whether a process with this pid exists.
func alive(pid int) bool {
	err := unix.Kill(pid, 0)
	return err == nil || err == unix.EPERM
}

type candidate struct {
	lock  Lock
	depth int
	mtime time.Time
	name  string
}

func better(a, b candidate) bool {
	if a.depth != b.depth {
		return a.depth > b.depth
	}
	if !a.mtime.Equal(b.mtime) {
		return a.mtime.After(b.mtime)
	}
	return a.name < b.name
}

func find(dir, cwd string, alive func(pid int) bool) (Lock, bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Lock{}, false
	}
	var best candidate
	found := false
	for _, e := range entries {
		port, ok := lockPort(e.Name())
		if !ok {
			continue
		}
		path := filepath.Join(dir, e.Name())
		pid, folders, mtime, ok := readLock(path)
		if !ok || pid <= 0 || !alive(pid) {
			continue
		}
		depth := matchDepth(folders, cwd)
		if depth == 0 {
			continue
		}
		c := candidate{Lock{Dir: dir, Path: path, Port: port}, depth, mtime, e.Name()}
		if !found || better(c, best) {
			best, found = c, true
		}
	}
	return best.lock, found
}

// lockPort parses "<port>.lock" with a decimal port from 10000 to 65535 and no
// leading zeros.
func lockPort(name string) (uint16, bool) {
	digits, ok := strings.CutSuffix(name, ".lock")
	if !ok || digits == "" || digits[0] == '0' {
		return 0, false
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(digits)
	if err != nil || n < minPort || n > maxPort {
		return 0, false
	}
	return uint16(n), true
}

// readLock opens the file without following a symlink or waiting on a FIFO,
// and decodes only pid and workspaceFolders.
func readLock(path string) (pid int, folders []string, mtime time.Time, ok bool) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return 0, nil, time.Time{}, false
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFREG {
		return 0, nil, time.Time{}, false
	}
	data, err := io.ReadAll(io.LimitReader(f, maxLockSize+1))
	if err != nil || len(data) > maxLockSize {
		return 0, nil, time.Time{}, false
	}
	var l struct {
		PID              int      `json:"pid"`
		WorkspaceFolders []string `json:"workspaceFolders"`
	}
	if json.Unmarshal(data, &l) != nil {
		return 0, nil, time.Time{}, false
	}
	return l.PID, l.WorkspaceFolders, time.Unix(st.Mtim.Unix()), true
}

// matchDepth returns the number of path components of the deepest workspace
// folder that is cwd or contains it, or 0 for no match. Relative folders are
// ignored.
func matchDepth(folders []string, cwd string) int {
	best := 0
	for _, wf := range folders {
		if !filepath.IsAbs(wf) {
			continue
		}
		wf = filepath.Clean(wf)
		if cwd != wf && !strings.HasPrefix(cwd, strings.TrimSuffix(wf, "/")+"/") {
			continue
		}
		depth := strings.Count(wf, "/")
		if wf == "/" {
			depth = 0
		}
		depth++ // the root matches with depth 1, so "no match" stays 0
		if depth > best {
			best = depth
		}
	}
	return best
}
