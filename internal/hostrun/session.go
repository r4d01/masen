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
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"github.com/r4d01/masen/internal/menu"
	"github.com/r4d01/masen/internal/profile"
	"github.com/r4d01/masen/internal/spec"
	"github.com/r4d01/masen/internal/summary"
)

// origin says where the editing copy's first text came from.
type origin int

const (
	fromExisting origin = iota // the profile being edited
	fromTemplate               // the empty template
	fromStarters               // built-in starting profiles
	fromClone                  // another profile (used by --init cloning)
)

// session is what --edit and --init share from the editing copy on.
type session struct {
	cfg  editConfig
	env  editEnv
	orig profile.Original
	sigs chan os.Signal
}

func (s *session) esc(str string) string { return summary.Escape(str) }

func (s *session) say(format string, a ...any) {
	fmt.Fprintf(s.env.stderr, "masen: "+format+"\n", a...)
}

// startSignals catches the four signals until the returned stop is called.
// They are never restored and never ignored.
func (s *session) startSignals() (stop func()) {
	s.sigs = make(chan os.Signal, 8)
	s.env.notify(s.sigs, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM, syscall.SIGHUP)
	return func() { s.env.stopNotify(s.sigs) }
}

func (s *session) abort(sig os.Signal) int {
	s.say("received %s; %s not changed", signalName(sig), s.esc(s.orig.Path))
	return 125
}

// pending returns a signal that arrived at a step boundary.
func (s *session) pending() (os.Signal, bool) {
	select {
	case sig := <-s.sigs:
		return sig, true
	default:
		return nil, false
	}
}

// askLine prints a prompt and reads one line, racing it against the signals.
// End of input gives the empty string.
func (s *session) askLine(prompt string) (line string, sig os.Signal) {
	fmt.Fprint(s.env.stderr, prompt)
	ch := make(chan string, 1)
	go func() { ch <- readLine(s.env.stdin) }()
	select {
	case sig := <-s.sigs:
		return "", sig
	case l := <-ch:
		return l, nil
	}
}

// yes reports whether a line answers y or yes.
func yes(line string) bool {
	a := strings.TrimSpace(line)
	return strings.EqualFold(a, "y") || strings.EqualFold(a, "yes")
}

// edit runs steps 5 to 9: the editing copy, the editor, the checks and the save.
func (s *session) edit(initial []byte, from origin) int {
	env, cfg, orig, esc, say := s.env, s.cfg, s.orig, s.esc, s.say
	sigs := s.sigs
	pending, abort := s.pending, s.abort

	dir, err := os.MkdirTemp("", "masen-edit-")
	if err != nil {
		say("cannot create the editing folder: %s", esc(err.Error()))
		return 125
	}
	keep := false

	// Registered after the caller's stop of the signals, so it runs first: the
	// signals stay caught until the folder is gone. Nothing between MkdirTemp
	// and here can return or panic; keep it that way, or the folder leaks.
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

	for {
		if sg, ok := pending(); ok {
			return abort(sg)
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
		if sg, ok := pending(); ok {
			return abort(sg)
		}
		data, err := readCopy(copyPath)
		if err != nil {
			say("%s; %s not changed", esc(err.Error()), esc(orig.Path))
			return 125
		}
		if bytes.Equal(data, initial) {
			save := from == fromTemplate
			if from == fromStarters || from == fromClone {
				line, sig := s.askLine("save it unchanged? [y/N] ")
				if sig != nil {
					return abort(sig)
				}
				save = yes(line)
			}
			if !save {
				say("no changes, %s not saved", esc(orig.Path))
				return 0
			}
		}

		// Step 6: check the text.
		if sg, ok := pending(); ok {
			return abort(sg)
		}
		p, err := profile.Parse(data)
		if err == nil {
			err = spec.Check(specMounts(p.Mounts), p.Allow, p.Env, cfg.Home)
		}
		if err != nil {
			text := err.Error()
			if errors.Is(err, profile.ErrNoProfileID) {
				text = "profileId is missing: add profileId: " + strconv.Quote(cfg.Cwd)
			}
			say("%s: %s", esc(orig.Path), esc(text))
			line, sig := s.askLine("edit again? [y/N] ")
			if sig != nil {
				return abort(sig)
			}
			if yes(line) {
				continue
			}
			fmt.Fprintf(env.stderr, "%s not changed\n", esc(orig.Path))
			return 125
		}

		// Step 7: save. Never interrupted.
		if sg, ok := pending(); ok {
			return abort(sg)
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
	menu                  func(in, out *os.File, mode menu.Mode, title string, rows []string, color bool, signals <-chan os.Signal) (menu.Result, error)
}

// defaultEditEnv is the environment of the real process.
func defaultEditEnv() editEnv {
	return editEnv{
		stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr,
		getenv:     os.Getenv,
		lookPath:   exec.LookPath,
		notify:     signal.Notify,
		stopNotify: signal.Stop,
		isTerminal: func(f *os.File) bool { return term.IsTerminal(int(f.Fd())) },
		menu:       menu.Run,
	}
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
