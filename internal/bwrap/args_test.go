package bwrap

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/r4d01/masen/internal/spec"
)

func closeAll(fs []*os.File) {
	for _, f := range fs {
		f.Close()
	}
}

func args(t *testing.T, s spec.Spec) ([]string, []*os.File) {
	t.Helper()
	argv, files, err := Args(s, "/work", []string{"/bin/sh", "-c", "x"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeAll(files) })
	return argv, files
}

// has reports whether the words appear one after the other in argv.
func has(argv []string, words ...string) bool { return index(argv, words...) >= 0 }

func index(argv []string, words ...string) int {
	for i := 0; i+len(words) <= len(argv); i++ {
		if reflect.DeepEqual(argv[i:i+len(words)], words) {
			return i
		}
	}
	return -1
}

func TestFixedPartsAndOrder(t *testing.T) {
	s := spec.Spec{
		Home: "/home/u",
		Env:  []spec.EnvVar{{Name: "A", Value: "1"}, {Name: "B", Value: "x y"}},
		Mounts: []spec.Mount{
			{Dest: "/home/u", Mode: spec.ModeHide, Dir: true},
			{Dest: "/work", Source: "/work", Mode: spec.ModeRW, Dir: true},
			{Dest: "/usr", Source: "/usr", Mode: spec.ModeRO, Dir: true},
		},
	}
	argv, files := args(t, s)
	if len(files) != 0 {
		t.Fatalf("files = %d", len(files))
	}
	want := []string{"--unshare-all", "--die-with-parent", "--new-session", "--clearenv",
		"--setenv", "A", "1", "--setenv", "B", "x y",
		"--tmpfs", "/tmp", "--tmpfs", "/run", "--dev", "/dev", "--proc", "/proc",
		"--tmpfs", "/home/u", "--bind", "/work", "/work", "--ro-bind", "/usr", "/usr",
		"--chdir", "/work", "/run/masen/masen", "__init", "--", "/bin/sh", "-c", "x"}
	if !reflect.DeepEqual(argv, want) {
		t.Fatalf("argv =\n%q\nwant\n%q", argv, want)
	}
}

func TestNoProgram(t *testing.T) {
	if _, _, err := Args(spec.Spec{}, "/w", nil); err == nil {
		t.Fatal("want error")
	}
}

func TestDefaultHomeIsWritableTmpfs(t *testing.T) {
	s := spec.Spec{Home: "/home/u", Mounts: []spec.Mount{
		{Dest: "/home/u", Mode: spec.ModeHide, Dir: true},
		{Dest: "/etc/secret", Source: "/etc/secret", Mode: spec.ModeHide, Dir: true, Hidden: true},
	}}
	argv, _ := args(t, s)
	if has(argv, "--remount-ro", "/home/u") {
		t.Fatal("default home must not be remounted read-only")
	}
	if !has(argv, "--tmpfs", "/home/u") || !has(argv, "--remount-ro", "/etc/secret") {
		t.Fatalf("argv = %q", argv)
	}
}

func TestReplacedHome(t *testing.T) {
	s := spec.Spec{Home: "/home/u", Mounts: []spec.Mount{
		{Dest: "/home/u", Source: "/home/u", Mode: spec.ModeRO, Dir: true, Origin: spec.OriginProject, Replaced: true},
	}}
	argv, _ := args(t, s)
	if !has(argv, "--ro-bind", "/home/u", "/home/u") || has(argv, "--tmpfs", "/home/u") {
		t.Fatalf("argv = %q", argv)
	}
	// A hidden home from the project file (not the default) is hidden and read-only.
	s.Mounts[0] = spec.Mount{Dest: "/home/u", Mode: spec.ModeHide, Dir: true, Origin: spec.OriginProject, Replaced: true}
	argv, _ = args(t, s)
	if !has(argv, "--remount-ro", "/home/u") {
		t.Fatalf("argv = %q", argv)
	}
}

func TestDirModes(t *testing.T) {
	s := spec.Spec{Mounts: []spec.Mount{
		{Dest: "/a", Source: "/ha", Mode: spec.ModeRO, Dir: true},
		{Dest: "/b", Source: "/hb", Mode: spec.ModeRW, Dir: true},
		{Dest: "/c", Source: "/hc", Mode: spec.ModeOverlay, Dir: true},
		{Dest: "/d", Source: "/hd", Mode: spec.ModeHide, Dir: true},
		{Dest: "/s", Source: "/run/sock", Mode: spec.ModeRW, Socket: true},
	}}
	argv, files := args(t, s)
	for _, w := range [][]string{
		{"--ro-bind", "/ha", "/a"}, {"--bind", "/hb", "/b"},
		{"--overlay-src", "/hc", "--tmp-overlay", "/c"},
		{"--tmpfs", "/d"}, {"--remount-ro", "/d"}, {"--bind", "/run/sock", "/s"},
	} {
		if !has(argv, w...) {
			t.Errorf("missing %q in %q", w, argv)
		}
	}
	if len(files) != 0 {
		t.Errorf("files = %d", len(files))
	}
}

func TestFileModes(t *testing.T) {
	dir := t.TempDir()
	host := filepath.Join(dir, "f")
	os.WriteFile(host, []byte("hello"), 0o600)
	s := spec.Spec{Mounts: []spec.Mount{
		{Dest: "/ro", Source: host, Mode: spec.ModeRO},
		{Dest: "/rw", Source: host, Mode: spec.ModeRW},
		{Dest: "/ov", Source: host, Mode: spec.ModeOverlay},
		{Dest: "/hi", Source: host, Mode: spec.ModeHide},
	}}
	argv, files := args(t, s)
	if !has(argv, "--ro-bind", host, "/ro") || !has(argv, "--bind", host, "/rw") {
		t.Fatalf("argv = %q", argv)
	}
	if !has(argv, "--bind-data", "4", "/ov") || !has(argv, "--ro-bind-data", "5", "/hi") {
		t.Fatalf("argv = %q", argv)
	}
	if len(files) != 2 {
		t.Fatalf("files = %d", len(files))
	}
	if b, _ := io.ReadAll(files[0]); string(b) != "hello" {
		t.Errorf("overlay file = %q", b)
	}
	if b, _ := io.ReadAll(files[1]); len(b) != 0 {
		t.Errorf("hidden file = %q", b)
	}
	if has(argv, "--remount-ro", "/hi") {
		t.Error("a hidden file needs no remount")
	}
}

func TestOverlayFileMissingClosesFiles(t *testing.T) {
	dir := t.TempDir()
	host := filepath.Join(dir, "f")
	os.WriteFile(host, nil, 0o600)
	s := spec.Spec{Mounts: []spec.Mount{
		{Dest: "/hi", Source: host, Mode: spec.ModeHide},
		{Dest: "/ov", Source: filepath.Join(dir, "missing"), Mode: spec.ModeOverlay},
	}}
	argv, files, err := Args(s, "/w", []string{"x"})
	if err == nil || argv != nil || files != nil {
		t.Fatalf("got %v %v %v", argv, files, err)
	}
}

func TestSymlink(t *testing.T) {
	s := spec.Spec{Mounts: []spec.Mount{{Dest: "/bin", Symlink: "usr/bin", Mode: spec.ModeRO}}}
	argv, _ := args(t, s)
	if !has(argv, "--symlink", "usr/bin", "/bin") {
		t.Fatalf("argv = %q", argv)
	}
}

func TestGeneratedSSHConfig(t *testing.T) {
	dir := t.TempDir()
	host := filepath.Join(dir, "ssh_config")
	big := strings.Repeat("# filler line\n", 20000) // larger than the pipe buffer
	os.WriteFile(host, []byte("Include /etc/ssh/ssh_config.d/*.conf\n"+big), 0o644)
	s := spec.Spec{Mounts: []spec.Mount{{Dest: "/etc/ssh/ssh_config", Source: host, Mode: spec.ModeRO, Generated: true}}}
	argv, files := args(t, s)
	if !has(argv, "--ro-bind-data", "4", "/etc/ssh/ssh_config") {
		t.Fatalf("argv = %q", argv)
	}
	b, _ := io.ReadAll(files[0])
	head := "Host *\n  ProxyCommand /run/masen/masen __connect %h %p\n"
	if !strings.HasPrefix(string(b), head) || !strings.HasSuffix(string(b), big) {
		t.Fatalf("content starts %q, len %d", b[:80], len(b))
	}
	if !strings.Contains(string(b), "\n# masen: dropped: Include /etc/ssh/ssh_config.d/*.conf\n") {
		t.Errorf("Include line not dropped: %q", b[:200])
	}
}

func TestSelfBinds(t *testing.T) {
	s := spec.Spec{Mounts: []spec.Mount{
		{Dest: "/work", Source: "/hw", Mode: spec.ModeRW, Dir: true},
		{Dest: "/work/a", Source: "/hw/a", Mode: spec.ModeRW, Dir: true, SelfBind: true},
		{Dest: "/ov", Source: "/ho", Mode: spec.ModeOverlay, Dir: true},
		{Dest: "/ov/b", Source: "/ho/b", Mode: spec.ModeOverlay, Dir: true, SelfBind: true},
	}}
	argv, _ := args(t, s)
	if !has(argv, "--bind", "/hw/a", "/work/a") {
		t.Errorf("rw self-bind missing: %q", argv)
	}
	if !has(argv, "--overlay-src", "/ho/b", "--tmp-overlay", "/ov/b") {
		t.Errorf("overlay self-bind missing: %q", argv)
	}
	for i, a := range argv {
		if a == "--bind" && strings.HasPrefix(argv[i+1], "/ho") {
			t.Errorf("host bind of an overlay source: %q", argv[i:i+3])
		}
	}
	for _, mode := range []spec.Mode{spec.ModeRO, spec.ModeHide, "weird"} {
		s := spec.Spec{Mounts: []spec.Mount{{Dest: "/x", Source: "/x", Mode: mode, Dir: true, SelfBind: true}}}
		if _, _, err := Args(s, "/w", []string{"x"}); err == nil {
			t.Errorf("self-bind with mode %q accepted", mode)
		}
	}
}

func TestUnknownMode(t *testing.T) {
	s := spec.Spec{Mounts: []spec.Mount{{Dest: "/x", Source: "/x", Mode: "weird"}}}
	if _, _, err := Args(s, "/w", []string{"x"}); err == nil {
		t.Fatal("want error")
	}
}

func TestRemountsLastDeepestFirst(t *testing.T) {
	s := spec.Spec{Home: "/home/u", Mounts: []spec.Mount{
		{Dest: "/home/u", Mode: spec.ModeHide, Dir: true},
		{Dest: "/h", Source: "/h", Mode: spec.ModeHide, Dir: true},
		{Dest: "/h/in", Source: "/hin", Mode: spec.ModeRW, Dir: true},
		{Dest: "/h/in/deep", Source: "/x", Mode: spec.ModeHide, Dir: true},
		{Dest: "/a", Source: "/a", Mode: spec.ModeHide, Dir: true},
		{Dest: "/z", Source: "/z", Mode: spec.ModeRO, Dir: true},
	}}
	argv, _ := args(t, s)
	var got []string
	last := -1
	for i, a := range argv {
		if a == "--remount-ro" {
			got = append(got, argv[i+1])
			last = i
		}
	}
	if want := []string{"/h/in/deep", "/a", "/h"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("remounts = %q, want %q", got, want)
	}
	if i := index(argv, "--ro-bind", "/z", "/z"); i < 0 || i > last {
		t.Fatalf("remounts not last: %q", argv)
	}
	if index(argv, "--chdir") < last {
		t.Fatalf("--chdir before remounts: %q", argv)
	}
}

func TestDescriptorNumbering(t *testing.T) {
	dir := t.TempDir()
	host := filepath.Join(dir, "f")
	os.WriteFile(host, nil, 0o600)
	s := spec.Spec{Mounts: []spec.Mount{
		{Dest: "/1", Source: host, Mode: spec.ModeHide},
		{Dest: "/2", Source: host, Mode: spec.ModeOverlay},
		{Dest: "/3", Source: host, Mode: spec.ModeHide},
	}}
	argv, files := args(t, s)
	if ControlFD != 3 || firstDataFD != 4 || len(files) != 3 {
		t.Fatal("constants or file count")
	}
	for i, d := range []string{"/1", "/2", "/3"} {
		fd := string(rune('4' + i))
		if !has(argv, "--ro-bind-data", fd, d) && !has(argv, "--bind-data", fd, d) {
			t.Errorf("fd %s for %s missing: %q", fd, d, argv)
		}
	}
}

func TestNeedsOverlay(t *testing.T) {
	file := spec.Spec{Mounts: []spec.Mount{{Dest: "/f", Mode: spec.ModeOverlay}}}
	if NeedsOverlay(file) {
		t.Error("a file overlay needs no overlay support")
	}
	self := spec.Spec{Mounts: []spec.Mount{
		{Dest: "/w", Mode: spec.ModeRW, Dir: true},
		{Dest: "/w/a", Mode: spec.ModeOverlay, Dir: true, SelfBind: true},
	}}
	if !NeedsOverlay(self) {
		t.Error("an overlay self-bind needs overlay support")
	}
	if NeedsOverlay(spec.Spec{Mounts: []spec.Mount{{Dest: "/w", Mode: spec.ModeRW, Dir: true}}}) {
		t.Error("rw needs none")
	}
}

func TestDevBind(t *testing.T) {
	s := spec.Spec{Mounts: []spec.Mount{
		{Dest: "/a", Source: "/ha", Mode: spec.ModeRO, Dir: true},
		{Dest: "/dev/ttyACM0", Source: "/dev/ttyUSB1", Mode: spec.ModeDev, Device: true},
		{Dest: "/z", Source: "/hz", Mode: spec.ModeRW, Dir: true},
	}}
	argv, _ := args(t, s)
	i := index(argv, "--dev-bind", "/dev/ttyUSB1", "/dev/ttyACM0")
	if i < 0 {
		t.Fatalf("missing --dev-bind: %q", argv)
	}
	if a, z := index(argv, "--ro-bind", "/ha", "/a"), index(argv, "--bind", "/hz", "/z"); !(a < i && i < z) {
		t.Errorf("--dev-bind not in path order: %q", argv)
	}
	if has(argv, "--remount-ro") {
		t.Errorf("unexpected --remount-ro: %q", argv)
	}
}

func TestDevBelowDirLeavesDirUnchanged(t *testing.T) {
	for _, mode := range []spec.Mode{spec.ModeHide, spec.ModeRO} {
		directory := spec.Mount{Dest: "/a", Source: "/ha", Mode: mode, Dir: true}
		without, _ := args(t, spec.Spec{Mounts: []spec.Mount{directory}})
		with, _ := args(t, spec.Spec{Mounts: []spec.Mount{directory,
			{Dest: "/a/tty0", Source: "/dev/tty0", Mode: spec.ModeDev, Device: true}}})
		if !has(with, "--dev-bind", "/dev/tty0", "/a/tty0") {
			t.Errorf("%s: missing --dev-bind: %q", mode, with)
		}
		var rest []string
		for i := 0; i < len(with); i++ {
			if with[i] == "--dev-bind" {
				i += 2
				continue
			}
			rest = append(rest, with[i])
		}
		if !reflect.DeepEqual(rest, without) {
			t.Errorf("%s: directory arguments changed:\n got %q\nwant %q", mode, rest, without)
		}
		if mode == spec.ModeHide && !has(with, "--remount-ro", "/a") {
			t.Errorf("hide: --remount-ro /a missing: %q", with)
		}
	}
}

func TestSelfBindDevIsAnError(t *testing.T) {
	s := spec.Spec{Mounts: []spec.Mount{{Dest: "/dev/x", Source: "/dev/x", Mode: spec.ModeDev, Device: true, SelfBind: true}}}
	if _, _, err := Args(s, "/w", []string{"x"}); err == nil {
		t.Fatal("self-bind with mode dev accepted")
	}
}

// overlayFails runs Args on an overlay file entry within a time limit. It
// checks that Args fails, names the path and returns no files.
func overlayFails(t *testing.T, src string) {
	t.Helper()
	type result struct {
		files []*os.File
		err   error
	}
	ch := make(chan result, 1)
	go func() {
		_, files, err := Args(spec.Spec{Mounts: []spec.Mount{{Dest: "/ov", Source: src, Mode: spec.ModeOverlay}}}, "/w", []string{"x"})
		ch <- result{files, err}
	}()
	select {
	case r := <-ch:
		if r.err == nil {
			closeAll(r.files)
			t.Fatal("Args succeeded")
		}
		if !strings.Contains(r.err.Error(), src) || !strings.Contains(r.err.Error(), "changed while being checked") {
			t.Errorf("error = %v", r.err)
		}
		if r.files != nil {
			t.Errorf("files = %v", r.files)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Args blocked")
	}
}

func TestOverlayFileSwappedForFIFO(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skip(err)
	}
	overlayFails(t, fifo)
}

func TestOverlayFileSwappedForSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	os.WriteFile(target, []byte("secret"), 0o000)
	link := filepath.Join(dir, "link")
	os.Symlink(target, link)
	overlayFails(t, link)
}

func TestOverlayFileSwappedForDevice(t *testing.T) {
	overlayFails(t, "/dev/null")
}

func TestOverlayFileIsBlocking(t *testing.T) {
	host := filepath.Join(t.TempDir(), "f")
	os.WriteFile(host, []byte("x"), 0o600)
	_, files := args(t, spec.Spec{Mounts: []spec.Mount{{Dest: "/ov", Source: host, Mode: spec.ModeOverlay}}})
	fl, _, errno := syscall.Syscall(syscall.SYS_FCNTL, files[0].Fd(), syscall.F_GETFL, 0)
	if errno != 0 || fl&syscall.O_NONBLOCK != 0 {
		t.Errorf("flags = %#x, errno %v", fl, errno)
	}
}

func TestOverlayFilePerms(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, mode os.FileMode) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p, mode); err != nil {
			t.Fatal(err)
		}
		return p
	}
	exe, plain := write("exe", 0o755), write("plain", 0o644)
	s := spec.Spec{Mounts: []spec.Mount{
		{Dest: "/exe", Source: exe, Mode: spec.ModeOverlay},
		{Dest: "/plain", Source: plain, Mode: spec.ModeOverlay},
		{Dest: "/hide", Source: exe, Mode: spec.ModeHide},
	}}
	argv, _ := args(t, s)
	if !has(argv, "--perms", "0700", "--bind-data", "4", "/exe") {
		t.Errorf("no --perms 0700 before the executable file: %q", argv)
	}
	if has(argv, "--perms", "0700", "--bind-data", "5", "/plain") || !has(argv, "--bind-data", "5", "/plain") {
		t.Errorf("wrong arguments for the plain file: %q", argv)
	}
	n := 0
	for _, a := range argv {
		if a == "--perms" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("--perms appears %d times, want 1: %q", n, argv)
	}
	for p, want := range map[string]os.FileMode{exe: 0o755, plain: 0o644} {
		if st, _ := os.Stat(p); st.Mode().Perm() != want {
			t.Errorf("host mode of %s = %v, want %v", p, st.Mode().Perm(), want)
		}
	}
}

func TestMountErrorNamesProfile(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can read a file with mode 000")
	}
	src := filepath.Join(t.TempDir(), "notes")
	if err := os.WriteFile(src, []byte("x"), 0o000); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		origin spec.Origin
		prefix string
	}{
		{"profile", spec.ProfileOrigin("tools"), "profile tools: "},
		{"top level", spec.OriginProject, ""},
		{"command line", spec.OriginCLI, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := spec.Mount{Dest: "/home/you/notes", Source: src, Mode: spec.ModeOverlay, Origin: tc.origin}
			_, files, err := Args(spec.Spec{Mounts: []spec.Mount{m}}, "/w", []string{"x"})
			if err == nil {
				closeAll(files)
				t.Fatal("Args succeeded")
			}
			want := tc.prefix + "mount /home/you/notes: open " + src + ": permission denied"
			if err.Error() != want {
				t.Errorf("error = %q, want %q", err, want)
			}
			if !errors.Is(err, fs.ErrPermission) {
				t.Errorf("the cause is lost: %v", err)
			}
		})
	}
}

func TestManualQuotesProfileMountError(t *testing.T) {
	page, err := os.ReadFile("../../manual/mounts.md")
	if err != nil {
		t.Fatal(err)
	}
	quote := "masen: profile tools: mount /home/you/notes: open /home/you/notes: permission denied"
	if !strings.Contains(string(page), quote) {
		t.Errorf("manual/mounts.md does not quote %q", quote)
	}
}
