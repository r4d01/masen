//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Each identifier in this file starts with fs or TestFS. Then it cannot collide
// with the other files of package e2e.

// fsEntry is one mount. It has a path and a mode.
type fsEntry struct{ Path, Mode string }

// fsVia states how mounts reach masen: from a project file or from --mount.
var fsVia = []string{"project file", "flag"}

// fsArgs returns the masen options for the entries. With via "project file" it
// writes the project file "fs" and selects it. With "flag" it uses --mount.
func fsArgs(t *testing.T, e *testEnv, via string, entries ...fsEntry) []string {
	t.Helper()
	if via == "project file" {
		var b strings.Builder
		b.WriteString("mounts:\n")
		for _, m := range entries {
			fmt.Fprintf(&b, "  %q: %s\n", m.Path, m.Mode)
		}
		e.writeProject(t, b.String())
		return nil
	}
	var args []string
	for _, m := range entries {
		args = append(args, "--mount", m.Path+":"+m.Mode)
	}
	return args
}

// fsRunSh runs a shell script in the sandbox with the given masen options.
func fsRunSh(t *testing.T, e *testEnv, opts []string, script string) result {
	t.Helper()
	args := append(append([]string{}, opts...), "sh", "-c", script)
	return run(t, e, args...)
}

// fsWatch records the listings of dirs. It returns a function that fails the
// test when one of them changed after that.
func fsWatch(t *testing.T, dirs ...string) func() {
	t.Helper()
	before := make([][]string, len(dirs))
	for i, d := range dirs {
		before[i] = listing(t, d)
	}
	return func() {
		t.Helper()
		for i, d := range dirs {
			sameListing(t, d, before[i])
		}
	}
}

func fsWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fsMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func fsSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func fsExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func fsRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// fsWantOK fails the test unless the run succeeded with exactly this stdout.
func fsWantOK(t *testing.T, r result, stdout string) {
	t.Helper()
	if r.Code != 0 || r.Stdout != stdout {
		t.Errorf("exit code %d, stdout %q; want 0 and %q\nstderr: %s", r.Code, r.Stdout, stdout, r.Stderr)
	}
}

// fsWantRefused fails the test unless masen refused to start (exit code 125) and
// its message contains each of words.
func fsWantRefused(t *testing.T, r result, words ...string) {
	t.Helper()
	if r.Code != 125 {
		t.Errorf("exit code %d, want 125\nstdout: %s\nstderr: %s", r.Code, r.Stdout, r.Stderr)
	}
	for _, w := range words {
		if !strings.Contains(r.Stderr, w) {
			t.Errorf("stderr does not name %q:\n%s", w, r.Stderr)
		}
	}
	if r.Stdout != "" {
		t.Errorf("program output although the sandbox must not start: %q", r.Stdout)
	}
}

// fsOutside creates the own directory of the test, outside the working directory and below the
// temporary home. The directory has a directory "d" (with the file "f") and a file "file".
func fsOutside(t *testing.T, e *testEnv) (dir, file string) {
	t.Helper()
	base := filepath.Join(e.Home, "ext")
	fsWrite(t, filepath.Join(base, "d", "f"), "hello\n")
	fsWrite(t, filepath.Join(base, "file"), "content\n")
	return filepath.Join(base, "d"), filepath.Join(base, "file")
}

func TestFSDefaultView(t *testing.T) {
	e := newEnv(t)
	token := filepath.Base(filepath.Dir(e.Home)) // unique for each test run
	hostTmp := filepath.Join("/tmp", "masen-e2e-host-"+token)
	fsWrite(t, hostTmp, "host\n")
	t.Cleanup(func() { os.Remove(hostTmp) })
	insideTmp := filepath.Join("/tmp", "masen-e2e-inside-"+token)
	t.Cleanup(func() { os.Remove(insideTmp) })
	check := fsWatch(t, e.Home)

	script := `
for p in /usr /etc; do
  test -d $p && echo "$p present"
  if touch $p/masen-test 2>/dev/null; then echo "$p WRITABLE"; fi
done
echo "home: $(ls -A "$HOME")"
touch "$HOME/scratch" && echo "home write ok"
test -e ` + hostTmp + ` && echo "HOST TMP VISIBLE"
touch ` + insideTmp + ` && echo "tmp write ok"
echo "run: $(ls -A /run)"
test -x /run/masen/masen && echo "masen present"
echo "pid1: $(cat /proc/1/comm)"
`
	r := fsRunSh(t, e, nil, script)
	want := "/usr present\n/etc present\nhome: project\nhome write ok\ntmp write ok\nrun: masen\nmasen present\npid1: bwrap\n"
	fsWantOK(t, r, want)
	if fsExists(insideTmp) {
		t.Errorf("a file written to /tmp inside the sandbox reached the host: %s", insideTmp)
	}
	check() // the written home file is absent and nothing else changed

	// Dirs that the default view omits. Skip a directory when the own directory
	// of the test is below it, because then masen mounts it there.
	for _, p := range []string{"/var", "/opt", "/srv"} {
		if strings.HasPrefix(e.Home, p+"/") {
			continue
		}
		r := fsRunSh(t, e, nil, "test -e "+p+" && echo present")
		if r.Code != 1 || r.Stdout != "" {
			t.Errorf("%s: exit code %d, stdout %q; want 1 and nothing (absent)\nstderr: %s", p, r.Code, r.Stdout, r.Stderr)
		}
	}
}

func TestFSCurrentDirWritable(t *testing.T) {
	e := newEnv(t)
	r := fsRunSh(t, e, nil, "echo data > created && echo ok")
	fsWantOK(t, r, "ok\n")
	if got := fsRead(t, filepath.Join(e.WorkDir, "created")); got != "data\n" {
		t.Errorf("host file content %q", got)
	}
}

func TestFSMountModesDir(t *testing.T) {
	for _, via := range fsVia {
		for _, mode := range []string{"ro", "rw", "overlay", "hide"} {
			t.Run(via+"/"+mode, func(t *testing.T) {
				if mode == "overlay" {
					needOverlay(t)
				}
				e := newEnv(t)
				dir, _ := fsOutside(t, e)
				opts := fsArgs(t, e, via, fsEntry{dir, mode})
				script := `
echo "list: $(ls -A ` + dir + `)"
echo "read: $(cat ` + dir + `/f 2>/dev/null)"
if touch ` + dir + `/new 2>/dev/null; then echo write-ok; else echo write-refused; fi
if rm ` + dir + `/f 2>/dev/null; then echo rm-ok; else echo rm-refused; fi
`
				check := fsWatch(t, e.Home)
				r := fsRunSh(t, e, opts, script)
				var want string
				switch mode {
				case "ro":
					want = "list: f\nread: hello\nwrite-refused\nrm-refused\n"
				case "rw":
					want = "list: f\nread: hello\nwrite-ok\nrm-ok\n"
				case "overlay":
					want = "list: f\nread: hello\nwrite-ok\nrm-ok\n"
				case "hide":
					want = "list: \nread: \nwrite-refused\nrm-refused\n"
				}
				fsWantOK(t, r, want)
				if mode == "rw" {
					if !fsExists(filepath.Join(dir, "new")) || fsExists(filepath.Join(dir, "f")) {
						t.Errorf("rw changes did not reach the host: %v", listing(t, dir))
					}
					return
				}
				check()
			})
		}
	}
}

func TestFSMountModesFile(t *testing.T) {
	for _, via := range fsVia {
		for _, mode := range []string{"ro", "rw", "overlay", "hide"} {
			t.Run(via+"/"+mode, func(t *testing.T) {
				if mode == "overlay" {
					needOverlay(t)
				}
				e := newEnv(t)
				_, file := fsOutside(t, e)
				opts := fsArgs(t, e, via, fsEntry{file, mode})
				script := `
echo "read: $(cat ` + file + ` 2>/dev/null)"
if echo more >> ` + file + ` 2>/dev/null; then echo write-ok; else echo write-refused; fi
echo "after: $(cat ` + file + ` 2>/dev/null)"
`
				check := fsWatch(t, e.Home)
				r := fsRunSh(t, e, opts, script)
				var want string
				switch mode {
				case "ro":
					want = "read: content\nwrite-refused\nafter: content\n"
				case "rw":
					want = "read: content\nwrite-ok\nafter: content\nmore\n"
				case "overlay":
					want = "read: content\nwrite-ok\nafter: content\nmore\n"
				case "hide":
					want = "read: \nwrite-refused\nafter: \n"
				}
				fsWantOK(t, r, want)
				if mode == "rw" {
					if got := fsRead(t, file); got != "content\nmore\n" {
						t.Errorf("rw write did not reach the host: %q", got)
					}
					return
				}
				check()
			})
		}
	}
}

func TestFSNestedOverrides(t *testing.T) {
	for _, via := range fsVia {
		t.Run(via+"/rw-parent", func(t *testing.T) {
			e := newEnv(t)
			data := filepath.Join(e.Home, "ext", "data")
			fsWrite(t, filepath.Join(data, "plain"), "plain\n")
			fsWrite(t, filepath.Join(data, "secret"), "s3cret\n")
			fsWrite(t, filepath.Join(data, "ro", "x"), "x\n")
			opts := fsArgs(t, e, via,
				fsEntry{data, "rw"},
				fsEntry{filepath.Join(data, "secret"), "hide"},
				fsEntry{filepath.Join(data, "ro"), "ro"})
			script := `
cd ` + data + `
echo "plain: $(cat plain)"
echo "secret: [$(cat secret)]"
if echo x >> secret 2>/dev/null; then echo secret-writable; fi
echo "ro: $(cat ro/x)"
if touch ro/new 2>/dev/null; then echo ro-writable; fi
touch new && echo new-ok
`
			r := fsRunSh(t, e, opts, script)
			fsWantOK(t, r, "plain: plain\nsecret: []\nro: x\nnew-ok\n")
			if got := fsRead(t, filepath.Join(data, "secret")); got != "s3cret\n" {
				t.Errorf("hidden host file changed: %q", got)
			}
			if !fsExists(filepath.Join(data, "new")) || fsExists(filepath.Join(data, "ro", "new")) {
				t.Errorf("unexpected host state: %v", listing(t, data))
			}
		})
		t.Run(via+"/overlay-parent", func(t *testing.T) {
			needOverlay(t)
			e := newEnv(t)
			data := filepath.Join(e.Home, "ext", "data")
			fsWrite(t, filepath.Join(data, "keep", "k"), "k\n")
			fsWrite(t, filepath.Join(data, "p"), "p\n")
			opts := fsArgs(t, e, via,
				fsEntry{data, "overlay"},
				fsEntry{filepath.Join(data, "keep"), "rw"})
			script := `
cd ` + data + `
touch in-overlay keep/in-keep && echo ok
echo "inside: $(ls -A . | tr '\n' ' ')"
`
			r := fsRunSh(t, e, opts, script)
			fsWantOK(t, r, "ok\ninside: in-overlay keep p \n")
			if fsExists(filepath.Join(data, "in-overlay")) {
				t.Errorf("an overlay write reached the host")
			}
			if !fsExists(filepath.Join(data, "keep", "in-keep")) {
				t.Errorf("the nested rw write did not reach the host")
			}
		})
	}
}

func TestFSMountErrors(t *testing.T) {
	t.Run("missing path", func(t *testing.T) {
		for _, via := range fsVia {
			t.Run(via, func(t *testing.T) {
				e := newEnv(t)
				missing := filepath.Join(e.Home, "ext", "nope")
				opts := fsArgs(t, e, via, fsEntry{missing, "ro"})
				check := fsWatch(t, e.Home)
				r := run(t, e, append(opts, "touch", "ran")...)
				fsWantRefused(t, r, missing, "does not exist")
				check()
			})
		}
	})
	t.Run("duplicate in project file", func(t *testing.T) {
		e := newEnv(t)
		dir, _ := fsOutside(t, e)
		// The same directory with two spellings.
		e.writeProject(t, fmt.Sprintf("mounts:\n  %q: ro\n  %q: rw\n", dir, dir+"/"))
		check := fsWatch(t, e.Home)
		r := run(t, e, "touch", "ran")
		fsWantRefused(t, r, dir)
		check()
	})
	t.Run("duplicate between project file and flag", func(t *testing.T) {
		e := newEnv(t)
		dir, _ := fsOutside(t, e)
		e.writeProject(t, fmt.Sprintf("mounts:\n  %q: ro\n", dir))
		check := fsWatch(t, e.Home)
		r := run(t, e, "--mount", dir+":rw", "touch", "ran")
		fsWantRefused(t, r, dir)
		check()
	})
	t.Run("duplicate between two flags", func(t *testing.T) {
		e := newEnv(t)
		dir, _ := fsOutside(t, e)
		check := fsWatch(t, e.Home)
		r := run(t, e, "--mount", dir, "--mount", dir+":rw", "touch", "ran")
		fsWantRefused(t, r, dir)
		check()
	})
}

func TestFSRenameProtection(t *testing.T) {
	setup := func(t *testing.T) *testEnv {
		e := newEnv(t)
		fsWrite(t, filepath.Join(e.WorkDir, "a", "b", "c", "f"), "f\n")
		return e
	}
	mvScript := `
for src in a a/b a/b/c; do
  if mv $src x-$$ 2>/dev/null; then echo "$src moved"; else echo "$src blocked"; fi
done
`
	for _, via := range fsVia {
		t.Run(via+"/rw", func(t *testing.T) {
			e := setup(t)
			opts := fsArgs(t, e, via, fsEntry{".", "rw"}, fsEntry{"a/b/c", "ro"})
			// When mv copies as a fallback, it can leave a copy in the writable project.
			// The protected tree must not move.
			check := fsWatch(t, e.ConfigDir, filepath.Join(e.WorkDir, "a"))
			r := fsRunSh(t, e, opts, mvScript)
			fsWantOK(t, r, "a blocked\na/b blocked\na/b/c blocked\n")
			check()
			if got := fsRead(t, filepath.Join(e.WorkDir, "a", "b", "c", "f")); got != "f\n" {
				t.Errorf("the protected file changed: %q", got)
			}
			// The intermediate directories stay writable.
			r = fsRunSh(t, e, opts, "touch a/b/new && echo ok")
			fsWantOK(t, r, "ok\n")
			if !fsExists(filepath.Join(e.WorkDir, "a", "b", "new")) {
				t.Errorf("a write into a/b did not reach the host")
			}
		})
		t.Run(via+"/overlay", func(t *testing.T) {
			needOverlay(t)
			e := setup(t)
			opts := fsArgs(t, e, via, fsEntry{".", "overlay"}, fsEntry{"a/b/c", "ro"})
			check := fsWatch(t, e.Home)
			r := fsRunSh(t, e, opts, "touch a/in-a a/b/in-b && echo ok && ls a a/b | tr '\\n' ' '")
			fsWantOK(t, r, "ok\na: b in-a  a/b: c in-b ")
			check() // nothing reached the host, also not in the intermediate directories
		})
	}
}

// TestFSRestrictiveParent checks that a nested entry under a ro or hide parent does not
// get a writable self-bind that cancels the parent.
func TestFSRestrictiveParent(t *testing.T) {
	setup := func(t *testing.T) *testEnv {
		e := newEnv(t)
		fsWrite(t, filepath.Join(e.WorkDir, "a", "b", "secret", "key"), "k\n")
		fsWrite(t, filepath.Join(e.WorkDir, "a", "b", "sibling"), "s\n")
		return e
	}
	t.Run("ro", func(t *testing.T) {
		e := setup(t)
		opts := fsArgs(t, e, "project file", fsEntry{"a", "ro"}, fsEntry{"a/b/secret", "hide"})
		check := fsWatch(t, e.ConfigDir, filepath.Join(e.WorkDir, "a"), filepath.Join(e.WorkDir, "a", "b"))
		r := fsRunSh(t, e, opts, "if touch a/b/new 2>/dev/null; then echo writable; else echo blocked; fi; cat a/b/sibling; ls a/b/secret | wc -l")
		fsWantOK(t, r, "blocked\ns\n0\n")
		check()
	})
	t.Run("hide", func(t *testing.T) {
		e := setup(t)
		opts := fsArgs(t, e, "project file", fsEntry{"a", "hide"}, fsEntry{"a/b/secret", "hide"})
		check := fsWatch(t, e.ConfigDir, filepath.Join(e.WorkDir, "a", "b"))
		r := fsRunSh(t, e, opts, "if test -e a/b/sibling; then echo visible; else echo missing; fi")
		fsWantOK(t, r, "missing\n")
		check()
	})
}

// fsHiddenEtc is the built-in list of hidden /etc paths.
var fsHiddenEtc = []string{
	"/etc/environment", "/etc/fstab", "/etc/machine-id", "/etc/subgid", "/etc/subuid",
	"/etc/wpa_supplicant", "/etc/NetworkManager/system-connections",
	"/etc/ssh/ssh_host_ecdsa_key", "/etc/ssh/ssh_host_ed25519_key", "/etc/ssh/ssh_host_rsa_key",
}

func TestFSHiddenEtc(t *testing.T) {
	e := newEnv(t)
	var script strings.Builder
	n := 0
	for _, p := range fsHiddenEtc {
		fi, err := os.Stat(p)
		if err != nil {
			t.Logf("%s does not exist on this host: skipped", p)
			continue
		}
		n++
		if fi.IsDir() {
			fmt.Fprintf(&script, "if [ -n \"$(ls -A %s)\" ]; then echo 'NOT EMPTY %s'; fi\n", p, p)
		} else {
			fmt.Fprintf(&script, "if [ ! -e %s ] || [ -s %s ]; then echo 'NOT EMPTY %s'; fi\n", p, p, p)
		}
	}
	if n == 0 {
		t.Skip("none of the hidden /etc paths exists on this host")
	}
	script.WriteString("echo done\n")
	check := fsWatch(t, e.Home)
	fsWantOK(t, fsRunSh(t, e, nil, script.String()), "done\n")
	check()
}

func TestFSHiddenEtcReplacedByEntry(t *testing.T) {
	const p = "/etc/machine-id"
	host, err := os.ReadFile(p)
	if err != nil || len(host) == 0 {
		t.Skipf("%s is missing or empty on this host", p)
	}
	for _, via := range fsVia {
		t.Run(via, func(t *testing.T) {
			e := newEnv(t)
			opts := fsArgs(t, e, via, fsEntry{p, "ro"})
			r := fsRunSh(t, e, opts, "cat "+p)
			fsWantOK(t, r, string(host))
		})
	}
}

func TestFSDefaultPaths(t *testing.T) {
	for _, via := range fsVia {
		t.Run(via+"/home-ro", func(t *testing.T) {
			e := newEnv(t)
			fsWrite(t, filepath.Join(e.Home, "marker"), "real home\n")
			opts := fsArgs(t, e, via, fsEntry{e.Home, "ro"})
			check := fsWatch(t, e.Home)
			script := `cat "$HOME/marker"; if touch "$HOME/new" 2>/dev/null; then echo WRITABLE; fi`
			fsWantOK(t, fsRunSh(t, e, opts, script), "real home\n")
			check()
		})
		t.Run(via+"/project-ro", func(t *testing.T) {
			e := newEnv(t)
			fsWrite(t, filepath.Join(e.WorkDir, "f"), "f\n")
			opts := fsArgs(t, e, via, fsEntry{".", "ro"})
			check := fsWatch(t, e.Home)
			fsWantOK(t, fsRunSh(t, e, opts, `cat f; if touch new 2>/dev/null; then echo WRITABLE; fi`), "f\n")
			check()
		})
		t.Run(via+"/project-overlay", func(t *testing.T) {
			needOverlay(t)
			e := newEnv(t)
			fsWrite(t, filepath.Join(e.WorkDir, "f"), "f\n")
			opts := fsArgs(t, e, via, fsEntry{".", "overlay"})
			check := fsWatch(t, e.Home)
			script := `echo changed > f && touch new && rm -f f2 && echo "$(cat f) $(ls | tr '\n' ' ')"`
			fsWantOK(t, fsRunSh(t, e, opts, script), "changed f new \n")
			check()
		})
	}
}

func TestFSRefusedMountPaths(t *testing.T) {
	paths := []string{"/", "/proc/self", "/dev", "/tmp", "/run", "/run/masen", "/etc/ssh/ssh_config"}
	for _, via := range fsVia {
		for _, p := range paths {
			t.Run(via+"/"+p, func(t *testing.T) {
				e := newEnv(t)
				opts := fsArgs(t, e, via, fsEntry{p, "ro"})
				check := fsWatch(t, e.Home)
				// If the sandbox started, the program would create a marker in the
				// project.
				r := fsRunSh(t, e, opts, "touch "+filepath.Join(e.WorkDir, "marker")+"; echo ran")
				fsWantRefused(t, r, p)
				check()
			})
		}
	}
}

func TestFSAllowedMountPaths(t *testing.T) {
	for _, via := range fsVia {
		t.Run(via+"/dev-null-refused", func(t *testing.T) {
			e := newEnv(t)
			opts := fsArgs(t, e, via, fsEntry{"/dev/null", "ro"})
			check := fsWatch(t, e.Home)
			fsWantRefused(t, fsRunSh(t, e, opts, "test -c /dev/null && echo char-device"), "/dev/null", "own /dev node")
			check()
		})
		t.Run(via+"/below-tmp", func(t *testing.T) {
			e := newEnv(t)
			dir, err := os.MkdirTemp("/tmp", "masen-e2e-fs-")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.RemoveAll(dir) })
			fsWrite(t, filepath.Join(dir, "f"), "below tmp\n")
			opts := fsArgs(t, e, via, fsEntry{dir, "rw"})
			check := fsWatch(t, e.Home)
			fsWantOK(t, fsRunSh(t, e, opts, "cat "+dir+"/f && touch "+dir+"/new"), "below tmp\n")
			check()
			if !fsExists(filepath.Join(dir, "new")) {
				t.Errorf("the rw write below /tmp did not reach the host")
			}
		})
		t.Run(via+"/below-run", func(t *testing.T) {
			e := newEnv(t)
			dir := "/run/user/" + strconv.Itoa(os.Getuid())
			if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
				t.Skipf("%s does not exist on this host", dir)
			}
			opts := fsArgs(t, e, via, fsEntry{dir, "ro"})
			check := fsWatch(t, e.Home)
			fsWantOK(t, fsRunSh(t, e, opts, "test -d "+dir+" && echo present"), "present\n")
			check()
		})
	}
}

func TestFSSymlinkCheck(t *testing.T) {
	for _, via := range fsVia {
		t.Run(via+"/git-hooks", func(t *testing.T) {
			e := newEnv(t)
			ssh := filepath.Join(e.Home, ".ssh")
			fsWrite(t, filepath.Join(ssh, "id"), "private\n")
			hooks := filepath.Join(e.WorkDir, ".git", "hooks")
			fsSymlink(t, ssh, hooks)
			opts := fsArgs(t, e, via, fsEntry{".git/hooks", "ro"})
			check := fsWatch(t, e.Home)
			r := fsRunSh(t, e, opts, "touch "+filepath.Join(e.WorkDir, "marker")+"; echo ran")
			fsWantRefused(t, r, hooks, ssh)
			check()
		})
		t.Run(via+"/secrets", func(t *testing.T) {
			e := newEnv(t)
			other := filepath.Join(e.Home, "other")
			fsWrite(t, filepath.Join(other, "key"), "key\n")
			secrets := filepath.Join(e.WorkDir, "secrets")
			fsSymlink(t, other, secrets)
			opts := fsArgs(t, e, via, fsEntry{"secrets/key", "hide"})
			check := fsWatch(t, e.Home)
			r := fsRunSh(t, e, opts, "touch "+filepath.Join(e.WorkDir, "marker")+"; echo ran")
			fsWantRefused(t, r, secrets, other)
			check()
		})
		t.Run(via+"/dotfiles", func(t *testing.T) {
			e := newEnv(t)
			fsWrite(t, filepath.Join(e.Home, "dotfiles", "gitconfig"), "[user]\n")
			gitconfig := filepath.Join(e.Home, ".gitconfig")
			fsSymlink(t, filepath.Join(e.Home, "dotfiles", "gitconfig"), gitconfig)
			opts := fsArgs(t, e, via, fsEntry{gitconfig, "ro"})
			check := fsWatch(t, e.Home)
			fsWantOK(t, fsRunSh(t, e, opts, `cat "$HOME/.gitconfig"`), "[user]\n")
			check()
		})
	}
}

// A run with mounted symlinks does not change the host. Bubblewrap must not
// create mount points or other items on the host.
func TestFSSymlinkMountsCreateNothing(t *testing.T) {
	e := newEnv(t)
	dot := filepath.Join(e.Home, "dotfiles")
	fsWrite(t, filepath.Join(dot, "gitconfig"), "[user]\n")
	gitconfig := filepath.Join(e.Home, ".gitconfig")
	fsSymlink(t, filepath.Join(dot, "gitconfig"), gitconfig)
	// A symlink in a read-only mount is also allowed.
	ro := filepath.Join(e.Home, "ext", "ro")
	fsWrite(t, filepath.Join(ro, "real"), "real\n")
	fsSymlink(t, "real", filepath.Join(ro, "link"))
	opts := fsArgs(t, e, "flag", fsEntry{gitconfig, "ro"}, fsEntry{ro, "ro"})
	check := fsWatch(t, e.Home, dot, ro)
	script := `cat "$HOME/.gitconfig" ` + ro + `/link; touch "$HOME/scratch"`
	fsWantOK(t, fsRunSh(t, e, opts, script), "[user]\nreal\n")
	check()
}

// Masen refuses a link in the working directory that is reachable only through the target
// of another link (~/trusted-alias -> workdir/planted -> ~/private).
func TestFSSymlinkChain(t *testing.T) {
	for _, via := range fsVia {
		t.Run(via, func(t *testing.T) {
			e := newEnv(t)
			private := filepath.Join(e.Home, "private")
			fsWrite(t, filepath.Join(private, "secret"), "secret\n")
			planted := filepath.Join(e.WorkDir, "planted")
			fsSymlink(t, private, planted)
			fsSymlink(t, planted, filepath.Join(e.Home, "trusted-alias"))
			opts := fsArgs(t, e, via, fsEntry{"~/trusted-alias", "ro"})
			check := fsWatch(t, e.Home)
			r := fsRunSh(t, e, opts, "cat "+filepath.Join(private, "secret")+"; echo ran")
			fsWantRefused(t, r, planted, private, "reached through")
			check()
		})
	}
}

func TestFSOverlayFileExecutable(t *testing.T) {
	needOverlay(t)
	for _, tc := range []struct {
		name string
		mode os.FileMode
		want string
	}{
		{"executable", 0o755, "ran\n"},
		{"plain", 0o644, "refused\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			_, file := fsOutside(t, e)
			script := "#!/bin/sh\necho ran\n"
			fsWrite(t, file, script)
			if err := os.Chmod(file, tc.mode); err != nil {
				t.Fatal(err)
			}
			opts := fsArgs(t, e, "option", fsEntry{file, "overlay"})
			check := fsWatch(t, e.Home)
			r := fsRunSh(t, e, opts, file+" 2>/dev/null || echo refused")
			fsWantOK(t, r, tc.want)
			check()
			if got := fsRead(t, file); got != script {
				t.Errorf("host contents changed: %q", got)
			}
			if st, err := os.Stat(file); err != nil || st.Mode().Perm() != tc.mode {
				t.Errorf("host mode = %v, %v; want %v", st.Mode().Perm(), err, tc.mode)
			}
		})
	}
}
