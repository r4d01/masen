package hostrun

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"github.com/r4d01/masen/internal/menu"
	"github.com/r4d01/masen/internal/profile"
	"github.com/r4d01/masen/internal/spec"
	"github.com/r4d01/masen/internal/summary"
)

// editConfig is what the --edit entry point needs. Cwd is only set when no
// profile name is given.
type editConfig struct {
	Home string
	Name string // --profile value, or "" for the current folder's profile
	Cwd  string // physical current folder
}

// editEnv holds what edit takes from the process, so tests can replace it.
// The three files must be *os.File: with another type exec.Cmd would put a
// pipe between the editor and the terminal, and swallow input meant for the
// reopen prompt.
type editEnv struct {
	stdin, stdout, stderr *os.File
	getenv                func(string) string
	lookPath              func(string) (string, error)
	notify                func(chan<- os.Signal, ...os.Signal)
	stopNotify            func(chan<- os.Signal)
	isTerminal            func(*os.File) bool
	menu                  func(in, out *os.File, title string, rows []string, color bool, signals <-chan os.Signal) (menu.Result, error)
}

// edit runs masen --edit and returns masen's exit code.
func edit(cfg editConfig) int {
	return editWith(cfg, editEnv{
		stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr,
		getenv:     os.Getenv,
		lookPath:   exec.LookPath,
		notify:     signal.Notify,
		stopNotify: signal.Stop,
		isTerminal: func(f *os.File) bool { return term.IsTerminal(int(f.Fd())) },
		menu:       menu.Run,
	})
}

// starterRows builds the menu rows: the starter's name first, then its title, and a mark when unverified.
func starterRows(starters []profile.Starter) []string {
	rows := make([]string, len(starters))
	for i, s := range starters {
		rows[i] = s.Name + "  " + s.Title
		if !s.Verified {
			rows[i] += " (unverified)"
		}
	}
	return rows
}

// startingLine is the line that replaces the menu: the names of the picked
// starters, or the empty template when none is picked.
func startingLine(names []string) string {
	if len(names) == 0 {
		return "masen: starting from the empty template"
	}
	return "masen: starting from " + strings.Join(names, ", ")
}

// editorCommand returns the editor command line (without the file) and where
// it came from: $VISUAL, $EDITOR or default.
func editorCommand(getenv func(string) string) (argv []string, source string) {
	for _, name := range []string{"VISUAL", "EDITOR"} {
		if f := strings.Fields(getenv(name)); len(f) > 0 {
			return f, "$" + name
		}
	}
	return []string{"vi"}, "default"
}

func signalName(s os.Signal) string {
	switch s {
	case syscall.SIGINT:
		return "SIGINT"
	case syscall.SIGQUIT:
		return "SIGQUIT"
	case syscall.SIGTERM:
		return "SIGTERM"
	case syscall.SIGHUP:
		return "SIGHUP"
	}
	return s.String()
}

func editWith(cfg editConfig, env editEnv) (code int) {
	esc := summary.Escape
	say := func(format string, a ...any) {
		fmt.Fprintf(env.stderr, "masen: "+format+"\n", a...)
	}

	orig, err := profile.ReadForEdit(cfg.Home, cfg.Name, cfg.Cwd)
	if err != nil {
		say("%s", esc(err.Error()))
		return 125
	}
	// Caught from here until masen exits; never restored, never ignored.
	sigs := make(chan os.Signal, 8)
	env.notify(sigs, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM, syscall.SIGHUP)
	defer env.stopNotify(sigs)

	abort := func(sig os.Signal) int {
		say("received %s; %s not changed", signalName(sig), esc(orig.Path))
		return 125
	}

	// Step 3: the first text of a new profile.
	initial := orig.Data
	fromStarters := false
	if !orig.Exists {
		initial = profile.Template(cfg.Name, cfg.Cwd)
		if env.isTerminal(env.stdin) && env.isTerminal(env.stderr) {
			title := "masen: new profile " + esc(orig.Path)
			color := summary.UseColor(true, env.getenv("NO_COLOR"))
			starters := profile.Starters()
			res, err := env.menu(env.stdin, env.stderr, title, starterRows(starters), color, sigs)
			switch {
			case err != nil:
				say("%s; %s not changed", esc(err.Error()), esc(orig.Path))
				return 125
			case res.Signal != nil:
				return abort(res.Signal)
			case res.Cancelled:
				say("cancelled; %s not changed", esc(orig.Path))
				return 125
			default:
				names := make([]string, len(res.Selected))
				for i, idx := range res.Selected {
					names[i] = starters[idx].Name
				}
				fmt.Fprintln(env.stderr, startingLine(names))
				if len(names) == 0 {
					break
				}
				initial = profile.StarterText(cfg.Name, cfg.Cwd, names)
				fromStarters = true
			}
		}
	}

	dir, err := os.MkdirTemp("", "masen-edit-")
	if err != nil {
		say("cannot create the editing folder: %s", esc(err.Error()))
		return 125
	}
	keep := false

	// Registered after stopNotify, so it runs first: the signals stay caught
	// until the folder is gone. Nothing between MkdirTemp and here can return
	// or panic; keep it that way, or the folder leaks.
	defer func() {
		if !keep {
			os.RemoveAll(dir)
		}
	}()

	copyPath := filepath.Join(dir, filepath.Base(orig.Path))
	if err := writeCopy(copyPath, initial); err != nil {
		say("cannot write the editing copy: %s", esc(err.Error()))
		return 125
	}

	pending := func() (os.Signal, bool) {
		select {
		case s := <-sigs:
			return s, true
		default:
			return nil, false
		}
	}

	// ask prints a prompt and reads one line, racing it against the signals.
	ask := func(prompt string) (yes bool, sig os.Signal) {
		fmt.Fprint(env.stderr, prompt)
		line := make(chan string, 1)
		go func() { line <- readLine(env.stdin) }()
		select {
		case s := <-sigs:
			return false, s
		case l := <-line:
			a := strings.TrimSpace(l)
			return strings.EqualFold(a, "y") || strings.EqualFold(a, "yes"), nil
		}
	}

	for {
		if s, ok := pending(); ok {
			return abort(s)
		}
		// Step 4: the editor.
		argv, source := editorCommand(env.getenv)
		found, err := env.lookPath(argv[0])
		if err != nil {
			if source == "default" {
				say("editor %q (default) not found: install it or set VISUAL or EDITOR", argv[0])
			} else {
				say("editor %q (from %s) not found: install it or set VISUAL or EDITOR", argv[0], source)
			}
			return 125
		}
		cmd := &exec.Cmd{
			Path:   found,
			Args:   append(argv, copyPath),
			Stdin:  env.stdin,
			Stdout: env.stdout,
			Stderr: env.stderr,
		}
		if err := cmd.Start(); err != nil {
			say("cannot start editor %q: %s", argv[0], esc(err.Error()))
			return 125
		}
		got, status := waitEditor(cmd, sigs)
		if got != nil {
			return abort(got)
		}
		if status != 0 {
			say("editor exited with status %d; %s not changed", status, esc(orig.Path))
			return 125
		}

		// Step 5: read the result.
		if s, ok := pending(); ok {
			return abort(s)
		}
		data, err := readCopy(copyPath)
		if err != nil {
			say("%s; %s not changed", esc(err.Error()), esc(orig.Path))
			return 125
		}
		if bytes.Equal(data, initial) {
			save := false
			if fromStarters {
				var sig os.Signal
				if save, sig = ask("save it unchanged? [y/N] "); sig != nil {
					return abort(sig)
				}
			}
			if !save {
				say("no changes, %s not saved", esc(orig.Path))
				return 0
			}
		}

		// Step 6: check the text.
		if s, ok := pending(); ok {
			return abort(s)
		}
		p, err := profile.Parse(data)
		if err == nil {
			err = spec.Check(specMounts(p.Mounts), p.Allow, p.Env, cfg.Home)
		}
		if err != nil {
			say("%s: %s", esc(orig.Path), esc(err.Error()))
			yes, sig := ask("edit again? [y/N] ")
			if sig != nil {
				return abort(sig)
			}
			if yes {
				continue
			}
			fmt.Fprintf(env.stderr, "%s not changed\n", esc(orig.Path))
			return 125
		}

		// Step 7: save. Never interrupted.
		if s, ok := pending(); ok {
			return abort(s)
		}
		err = profile.Save(cfg.Home, orig, data)
		var conflict *profile.Conflict
		switch {
		case err == nil:
			fmt.Fprintf(env.stderr, "saved %s\n", esc(orig.Path))
			return 0
		case errors.As(err, &conflict):
			keep = true
			say("%s changed while you were editing; your text is in %s", esc(orig.Path), esc(copyPath))
			return 125
		default:
			say("%s", esc(err.Error()))
			return 125
		}
	}
}

// waitEditor waits for the editor. SIGINT and SIGQUIT are dropped (the
// terminal delivered them to the editor too), SIGTERM and SIGHUP are
// forwarded. It returns the SIGTERM or SIGHUP seen, if any, and the exit
// status (128 plus the signal number for an editor killed by a signal).
func waitEditor(cmd *exec.Cmd, sigs chan os.Signal) (got os.Signal, status int) {
	stop := make(chan struct{})
	done := make(chan os.Signal)
	go func() {
		var seen os.Signal
		for {
			select {
			case s := <-sigs:
				if s == syscall.SIGTERM || s == syscall.SIGHUP {
					seen = s
					cmd.Process.Signal(s)
				}
			case <-stop:
				done <- seen
				return
			}
		}
	}()
	cmd.Wait() // the status is read from ProcessState
	close(stop)
	got = <-done
	// Whatever is still buffered arrived while the editor ran.
	for {
		select {
		case s := <-sigs:
			if s == syscall.SIGTERM || s == syscall.SIGHUP {
				got = s
			}
			continue
		default:
		}
		break
	}
	switch ps := cmd.ProcessState; {
	case ps == nil:
		return got, 1
	case ps.ExitCode() >= 0:
		return got, ps.ExitCode()
	default:
		if ws, ok := ps.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return got, 128 + int(ws.Signal())
		}
		return got, 1
	}
}

func writeCopy(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// readCopy reads the edited copy by path: editors often replace the file, so
// an earlier descriptor could be stale. The limit only bounds memory; Parse
// reports the size.
func readCopy(path string) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("%s: not a regular file (%v)", path, err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: not a regular file", path)
	}
	return io.ReadAll(io.LimitReader(f, 1<<20+1))
}

// readLine reads up to a newline one byte at a time, so no input that belongs
// to the next editor run is consumed.
func readLine(r io.Reader) string {
	var line []byte
	b := make([]byte, 1)
	for {
		n, err := r.Read(b)
		if n == 1 {
			if b[0] == '\n' {
				break
			}
			line = append(line, b[0])
		}
		if err != nil {
			break
		}
	}
	return string(line)
}
