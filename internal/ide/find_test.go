package ide

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func lockJSON(pid int, folders ...string) string {
	q := make([]string, len(folders))
	for i, f := range folders {
		q[i] = fmt.Sprintf("%q", f)
	}
	return fmt.Sprintf(`{"pid":%d,"workspaceFolders":[%s],"ideName":"Visual Studio Code","transport":"ws","authToken":"x"}`, pid, strings.Join(q, ","))
}

func put(t *testing.T, dir, name, content string, mtime time.Time) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

var epoch = time.Unix(1_700_000_000, 0)

func always(int) bool { return true }

func TestFindMatch(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "12345.lock", lockJSON(10, "/a/b"), epoch)
	l, ok := find(dir, "/a/b", always)
	if !ok || l.Port != 12345 || l.Path != filepath.Join(dir, "12345.lock") || l.Dir != dir {
		t.Fatalf("got %+v %v", l, ok)
	}
}

func TestFindSkips(t *testing.T) {
	dir := t.TempDir()
	good := lockJSON(10, "/a/b")
	put(t, dir, "10001.lock", lockJSON(11, "/a/b"), epoch) // dead
	put(t, dir, "10002.lock", lockJSON(0, "/a/b"), epoch)
	put(t, dir, "10003.lock", lockJSON(-5, "/a/b"), epoch)
	put(t, dir, "10004.lock", "{not json", epoch)
	put(t, dir, "10005.lock", "", epoch)
	put(t, dir, "10006.lock", lockJSON(10, "/a/b")+strings.Repeat(" ", 64<<10), epoch)
	other := t.TempDir()
	put(t, other, "x", good, epoch)
	if err := os.Symlink(filepath.Join(other, "x"), filepath.Join(dir, "10007.lock")); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(filepath.Join(dir, "10008.lock"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "12345.lock"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"abc.lock", "012345.lock", "3128.lock", "9999.lock", "65536.lock", "12345.json"} {
		put(t, dir, n, good, epoch)
	}
	var called []int
	alive := func(pid int) bool { called = append(called, pid); return pid == 10 }
	done := make(chan struct{})
	go func() {
		defer close(done)
		if l, ok := find(dir, "/a/b", alive); ok {
			t.Errorf("found %+v", l)
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("find blocked")
	}
	for _, p := range called {
		if p <= 0 {
			t.Errorf("alive called with %d", p)
		}
	}
}

func TestFindPortRange(t *testing.T) {
	for _, n := range []string{"10000.lock", "65535.lock"} {
		dir := t.TempDir()
		put(t, dir, n, lockJSON(10, "/a"), epoch)
		if _, ok := find(dir, "/a", always); !ok {
			t.Errorf("%s not read", n)
		}
	}
}

func TestFindTolerant(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "10001.lock", `{"pid":10,"workspaceFolders":["/a"],"future":[1,2]}`, epoch)
	if _, ok := find(dir, "/a", always); !ok {
		t.Error("unknown fields refused")
	}
	dir = t.TempDir()
	put(t, dir, "10001.lock", `{"pid":10,"workspaceFolders":["/a"]}`, epoch)
	if _, ok := find(dir, "/a", always); !ok {
		t.Error("missing authToken refused")
	}
}

func TestFindNoMatch(t *testing.T) {
	if _, ok := find(filepath.Join(t.TempDir(), "none"), "/a", always); ok {
		t.Error("missing folder matched")
	}
	dir := t.TempDir()
	if _, ok := find(dir, "/a", always); ok {
		t.Error("empty folder matched")
	}
	put(t, dir, "10001.lock", lockJSON(10, "/other", "rel/a", "a", "/a/bc"), epoch)
	if _, ok := find(dir, "/a/b", always); ok {
		t.Error("non-matching workspace matched")
	}
	if _, ok := find(dir, "/rel/a", always); ok {
		t.Error("relative workspace matched")
	}
}

func TestFindNested(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "10001.lock", lockJSON(10, "/a/b"), epoch)
	if _, ok := find(dir, "/a/b/c/d", always); !ok {
		t.Error("nested folder not matched")
	}
	if _, ok := find(dir, "/a/bc", always); ok {
		t.Error("shared prefix matched")
	}
}

func TestFindChoice(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "10001.lock", lockJSON(10, "/a/b"), epoch.Add(time.Hour))
	put(t, dir, "10002.lock", lockJSON(10, "/a/b/c"), epoch)
	if l, _ := find(dir, "/a/b/c", always); l.Port != 10002 {
		t.Errorf("deepest should win over newer: %d", l.Port)
	}
	dir = t.TempDir()
	put(t, dir, "10001.lock", lockJSON(10, "/a"), epoch)
	put(t, dir, "10002.lock", lockJSON(10, "/a"), epoch.Add(time.Minute))
	if l, _ := find(dir, "/a", always); l.Port != 10002 {
		t.Errorf("newest should win: %d", l.Port)
	}
	dir = t.TempDir()
	put(t, dir, "10003.lock", lockJSON(10, "/a"), epoch)
	put(t, dir, "10002.lock", lockJSON(10, "/a"), epoch)
	if l, _ := find(dir, "/a", always); l.Port != 10002 {
		t.Errorf("smaller name should win: %d", l.Port)
	}
}

func TestFindReadOnly(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "10001.lock", lockJSON(10, "/a"), epoch)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o700)
	if _, ok := find(dir, "/a", always); !ok {
		t.Error("read-only folder not read")
	}
}

func TestDir(t *testing.T) {
	if got := Dir("/home/u"); got != "/home/u/.claude/ide" {
		t.Errorf("Dir = %q", got)
	}
}

func TestFindRealAlive(t *testing.T) {
	home := t.TempDir()
	dir := Dir(home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	put(t, dir, "10001.lock", lockJSON(os.Getpid(), "/a"), epoch)
	if l, ok := Find(home, "/a"); !ok || l.Port != 10001 {
		t.Errorf("Find = %+v %v", l, ok)
	}
}
