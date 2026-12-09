package spec

import (
	"net"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestDevNodesRefused(t *testing.T) {
	f := newFixture(t)
	for _, n := range DevNodes {
		paths := []string{n.Path, "/dev/." + n.Path[4:], "//" + n.Path[1:]}
		if n.Subtree {
			paths = append(paths, n.Path+"/x", n.Path+"/a/b")
		}
		for _, p := range paths {
			for _, mode := range []Mode{ModeRO, ModeDev} {
				_, err := f.build(nil, []MountEntry{me(p, mode)})
				wantErr(t, err, "refused", "own /dev node")
				wantErr(t, Check([]MountEntry{me(p, mode)}, nil, nil, "/home/u"), "refused")
			}
		}
		if !n.Subtree {
			for _, p := range []string{n.Path + "/x", n.Path + "x"} {
				if why := refusedReason(p); why != "" {
					t.Errorf("%s refused: %s", p, why)
				}
			}
		}
		if n.Subtree {
			if why := refusedReason(n.Path + "x"); why != "" {
				t.Errorf("%sx refused: %s", n.Path, why)
			}
		}
	}
	for _, p := range []string{"/dev/kvm", "/dev/ttyACM0", "/dev/ptsx", "/dev/bus/usb/001/004", "/dev/serial/by-id/x"} {
		if why := refusedReason(p); why != "" {
			t.Errorf("%s refused: %s", p, why)
		}
	}
}

// realBuild builds against the real file system with a temporary current
// folder outside every path used by the entries.
func realBuild(t *testing.T, cli ...MountEntry) (Spec, string, error) {
	t.Helper()
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	cwd := filepath.Join(dir, "proj")
	os.MkdirAll(cwd, 0o755)
	s, err := Build(Input{Cwd: cwd, Env: []string{"HOME=" + dir}, Masen: "/opt/masen", CLI: cli})
	return s, dir, err
}

func TestDeviceModes(t *testing.T) {
	if _, err := os.Lstat("/dev/null"); err != nil {
		t.Skip(err)
	}
	// dev on a character device, through a symlink outside the current folder.
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	cwd := filepath.Join(dir, "proj")
	os.MkdirAll(cwd, 0o755)
	if err := os.Symlink("/dev/null", filepath.Join(dir, "dev0")); err != nil {
		t.Fatal(err)
	}
	in := Input{Cwd: cwd, Env: []string{"HOME=" + dir}, Masen: "/opt/masen"}
	link := filepath.Join(dir, "dev0")
	in.CLI = []MountEntry{me(link, ModeDev)}
	s, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	checkSelfBinds(t, s)
	if m := mustFind(t, s, link); !m.Device || m.Block || m.Source != "/dev/null" || m.Dir {
		t.Errorf("%+v", m)
	}
	for _, mode := range []Mode{ModeHide, ModeRO, ModeOverlay, ModeRW} {
		in.CLI = []MountEntry{me(link, mode)}
		_, err := Build(in)
		wantErr(t, err, "a character device can only be mounted with dev", ": dev\"")
	}
	// A symlink to a device inside the current folder is the symlink check's.
	in.CLI = []MountEntry{me("devlink", ModeDev)}
	os.Symlink("/dev/null", filepath.Join(cwd, "devlink"))
	if _, err := Build(in); err == nil {
		t.Error("symlink to a device inside the current folder accepted")
	}
}

func TestDevNodeSelfBinds(t *testing.T) {
	// The fixture can't create device nodes, so mark a regular file as the
	// device by building mounts directly.
	mounts := []Mount{
		{Dest: "/w", Source: "/w", Mode: ModeRW, Dir: true},
		{Dest: "/w/a/b/dev0", Source: "/dev/null", Mode: ModeDev, Device: true},
	}
	sb := selfBinds(mounts)
	got := map[string]bool{}
	for _, m := range sb {
		got[m.Dest] = true
	}
	if len(got) != 2 || !got["/w/a"] || !got["/w/a/b"] || got["/w/a/b/dev0"] {
		t.Errorf("self-binds %v", sb)
	}
}

func TestDevOnNonDevice(t *testing.T) {
	f := newFixture(t)
	f.dirs("/dev/bus/usb")
	f.files("/home/u/file")
	_, err := f.build(nil, []MountEntry{me("/dev/bus/usb", ModeDev)})
	wantErr(t, err, `mount "/dev/bus/usb": dev needs a device node, and this is a folder; add one entry per device`)
	_, err = f.build(nil, []MountEntry{me("~/file", ModeDev)})
	wantErr(t, err, "this is a regular file", "use ro, rw, overlay or hide")
	if _, err := f.build(nil, []MountEntry{me("~/file", ModeOverlay), me("/dev/bus/usb", ModeOverlay)}); err != nil {
		t.Errorf("overlay on file and folder: %v", err)
	}
}

func TestDevOnNonDeviceSocketAndFIFO(t *testing.T) {
	f := newFixture(t)
	if err := syscall.Mkfifo(f.root+"/home/u/fifo", 0o600); err != nil {
		t.Skip(err)
	}
	for _, mode := range []Mode{ModeDev, ModeOverlay} {
		done := make(chan error, 1)
		go func() {
			_, err := f.build(nil, []MountEntry{me("~/fifo", mode)})
			done <- err
		}()
		select {
		case err := <-done:
			if mode == ModeDev {
				wantErr(t, err, "this is a FIFO", "use ro, rw, overlay or hide")
			} else {
				wantErr(t, err, `mount "~/fifo"`, "overlay needs a regular file or a folder", "a FIFO", "use ro, rw or hide")
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s on a FIFO blocked", mode)
		}
	}
	for _, mode := range []Mode{ModeRO, ModeRW, ModeHide} {
		if _, err := f.build(nil, []MountEntry{me("~/fifo", mode)}); err != nil {
			t.Errorf("%s on a FIFO refused: %v", mode, err)
		}
	}
}

func TestOverlayOnSocket(t *testing.T) {
	f := newFixture(t)
	f.dirs("/run/user/1000")
	l, err := net.Listen("unix", f.root+"/run/user/1000/agent")
	if err != nil {
		t.Skip(err)
	}
	defer l.Close()
	_, err = f.build(nil, []MountEntry{me("/run/user/1000/agent", ModeOverlay)})
	wantErr(t, err, "a socket", "use ro, rw or hide")
}

func TestBlockDevice(t *testing.T) {
	var found string
	for _, p := range []string{"/dev/loop0", "/dev/sda", "/dev/nvme0n1", "/dev/mmcblk0", "/dev/ram0", "/dev/vda"} {
		if fi, err := os.Lstat(p); err == nil && fi.Mode()&os.ModeDevice != 0 && fi.Mode()&os.ModeCharDevice == 0 {
			found = p
			break
		}
	}
	if found == "" {
		t.Skip("no block device among the listed ones")
	}
	s, _, err := realBuild(t, me(found, ModeDev))
	if err != nil {
		t.Fatal(err)
	}
	if m := mustFind(t, s, found); !m.Device || !m.Block {
		t.Errorf("%+v", m)
	}
	_, _, err = realBuild(t, me(found, ModeRO))
	wantErr(t, err, "a block device can only be mounted with dev")
}
