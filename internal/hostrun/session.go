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

// newSession catches the four signals, which are never restored and never
// ignored, until the returned stop is called.
func newSession(cfg editConfig, env editEnv, orig profile.Original) (s *session, stop func()) {
	s = &session{cfg: cfg, env: env, orig: orig, sigs: make(chan os.Signal, 8)}
	env.notify(s.sigs, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM, syscall.SIGHUP)
	return s, func() { env.stopNotify(s.sigs) }
}

// say prints a masen line that doesn't end the command.
func (s *session) say(format string, a ...any) {
	fmt.Fprintf(s.env.stderr, "masen: "+format+"\n", a...)
}

func (s *session) abort(sig os.Signal) int {
	return failf(s.env.stderr, "received %s; %s not changed", signalName(sig), summary.Escape(s.orig.Path))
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

// yesNo reads an answer: y or yes gives (true, true), n or no gives
// (false, true), any case; anything else gives ok false.
func yesNo(line string) (yes, ok bool) {
	a := strings.TrimSpace(line)
	switch {
	case strings.EqualFold(a, "y"), strings.EqualFold(a, "yes"):
		return true, true
	case strings.EqualFold(a, "n"), strings.EqualFold(a, "no"):
		return false, true
	}
	return false, false
}

// yes reports whether a line answers y or yes.
func yes(line string) bool {
	answer, _ := yesNo(line)
	return answer
}

// flow tells the editing loop what to do after a step.
type flow int

const (
	proceed flow = iota // go on with the next step
	reopen              // run the editor again
	finish              // stop with the step's exit code
)

// edit makes the editing copy of the profile, runs the editor on it until the
// text is valid or the user stops, and saves it. It returns masen's exit code.
func (s *session) edit(initial []byte, from origin) int {
	dir, err := os.MkdirTemp("", "masen-edit-")
	if err != nil {
		return failf(s.env.stderr, "cannot create the editing folder: %s", summary.Escape(err.Error()))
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

	copyPath := filepath.Join(dir, filepath.Base(s.orig.Path))
	if err := writeCopy(copyPath, initial); err != nil {
		return failf(s.env.stderr, "cannot write the editing copy: %s", summary.Escape(err.Error()))
	}

	for {
		if code, f := s.runEditor(copyPath); f == finish {
			return code
		}
		data, code, f := s.readResult(copyPath, initial, from)
		if f == finish {
			return code
		}
		code, f = s.checkText(data)
		if f == reopen {
			continue
		}
		if f == finish {
			return code
		}
		code, keep = s.save(data, copyPath)
		return code
	}
}

// runEditor runs the editor on the copy and waits for it.
func (s *session) runEditor(copyPath string) (code int, f flow) {
	if sig, ok := s.pending(); ok {
		return s.abort(sig), finish
	}
	argv, source := editorCommand(s.env.getenv)
	found, err := s.env.lookPath(argv[0])
	if err != nil {
		if source == "default" {
			return failf(s.env.stderr, "editor %q (default) not found: install it or set VISUAL or EDITOR", argv[0]), finish
		}
		return failf(s.env.stderr, "editor %q (from %s) not found: install it or set VISUAL or EDITOR", argv[0], source), finish
	}
	cmd := &exec.Cmd{
		Path:   found,
		Args:   append(argv, copyPath),
		Stdin:  s.env.stdin,
		Stdout: s.env.stdout,
		Stderr: s.env.stderr,
	}
	if err := cmd.Start(); err != nil {
		return failf(s.env.stderr, "cannot start editor %q: %s", argv[0], summary.Escape(err.Error())), finish
	}
	got, status := waitEditor(cmd, s.sigs)
	if got != nil {
		return s.abort(got), finish
	}
	if status != 0 {
		return failf(s.env.stderr, "editor exited with status %d; %s not changed", status, summary.Escape(s.orig.Path)), finish
	}
	return 0, proceed
}

// readResult reads the edited copy. When the text is unchanged it finishes
// with 0, unless the profile came from the empty template or the user wants
// it saved anyway (asked for starters and clones).
func (s *session) readResult(copyPath string, initial []byte, from origin) (data []byte, code int, f flow) {
	if sig, ok := s.pending(); ok {
		return nil, s.abort(sig), finish
	}
	data, err := readCopy(copyPath)
	if err != nil {
		return nil, failf(s.env.stderr, "%s; %s not changed", summary.Escape(err.Error()), summary.Escape(s.orig.Path)), finish
	}
	if !bytes.Equal(data, initial) {
		return data, 0, proceed
	}
	save := from == fromTemplate
	if from == fromStarters || from == fromClone {
		line, sig := s.askLine("save it unchanged? [y/N] ")
		if sig != nil {
			return nil, s.abort(sig), finish
		}
		save = yes(line)
	}
	if !save {
		s.say("no changes, %s not saved", summary.Escape(s.orig.Path))
		return nil, 0, finish
	}
	return data, 0, proceed
}

// checkText parses and checks the text. When it fails, it asks whether to edit
// again.
func (s *session) checkText(data []byte) (code int, f flow) {
	if sig, ok := s.pending(); ok {
		return s.abort(sig), finish
	}
	p, err := profile.Parse(data)
	if err == nil {
		err = spec.Check(specMounts(p.Mounts), p.Allow, p.Env, s.cfg.Home)
	}
	if err == nil {
		return 0, proceed
	}
	text := err.Error()
	if errors.Is(err, profile.ErrNoProfileID) {
		text = "profileId is missing: add profileId: " + strconv.Quote(s.cfg.Cwd)
	}
	s.say("%s: %s", summary.Escape(s.orig.Path), summary.Escape(text))
	line, sig := s.askLine("edit again? [y/N] ")
	if sig != nil {
		return s.abort(sig), finish
	}
	if yes(line) {
		return 0, reopen
	}
	fmt.Fprintf(s.env.stderr, "%s not changed\n", summary.Escape(s.orig.Path))
	return 125, finish
}

// save writes the checked text to the profile. It is never interrupted once
// started. kept reports that the editing copy must stay, because it holds the
// only copy of the user's text.
func (s *session) save(data []byte, copyPath string) (code int, kept bool) {
	if sig, ok := s.pending(); ok {
		return s.abort(sig), false
	}
	err := profile.Save(s.cfg.Home, s.orig, data)
	var conflict *profile.Conflict
	switch {
	case err == nil:
		fmt.Fprintf(s.env.stderr, "saved %s\n", summary.Escape(s.orig.Path))
		return 0, false
	case errors.As(err, &conflict):
		return failf(s.env.stderr, "%s changed while you were editing; your text is in %s", summary.Escape(s.orig.Path), summary.Escape(copyPath)), true
	default:
		return failf(s.env.stderr, "%s", summary.Escape(err.Error())), false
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
	menu                  func(in, out *os.File, opts menu.Options) (menu.Result, error)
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

// waitEditor waits for the editor. SIGINT and SIGQUIT are dropped (the
// terminal delivered them to the editor too), SIGTERM and SIGHUP are
// forwarded. It returns the SIGTERM or SIGHUP seen, if any, and the exit
// status (128 plus the signal number for an editor killed by a signal).
func waitEditor(cmd *exec.Cmd, sigs chan os.Signal) (got os.Signal, status int) {
	waited := wait(cmd)
	for {
		select {
		case s := <-sigs:
			if s == syscall.SIGTERM || s == syscall.SIGHUP {
				got = s
				_ = cmd.Process.Signal(s)
			}
		case <-waited:
			// Whatever is still buffered arrived while the editor ran.
			for {
				select {
				case s := <-sigs:
					if s == syscall.SIGTERM || s == syscall.SIGHUP {
						got = s
					}
				default:
					return got, statusCode(cmd.ProcessState)
				}
			}
		}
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
