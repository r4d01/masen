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

	"github.com/r4d01/masen/internal/project"
	"github.com/r4d01/masen/internal/source"
	"github.com/r4d01/masen/internal/summary"
)

// session is the editing copy of --edit and --import: the editor, the checks
// and the save.
type session struct {
	cfg  editConfig
	env  editEnv
	orig project.Original
	sigs chan os.Signal

	// imported is true when the text came from a template. Masen then asks
	// before it saves an unchanged text.
	imported bool
}

// newSession catches the four signals until the caller calls the returned
// stop. It never restores the signals and never ignores them.
func newSession(cfg editConfig, env editEnv, orig project.Original) (s *session, stop func()) {
	s = &session{cfg: cfg, env: env, orig: orig, sigs: make(chan os.Signal, 8)}
	env.notify(s.sigs, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM, syscall.SIGHUP)
	return s, func() { env.stopNotify(s.sigs) }
}

// say prints a masen line that does not end the command.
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

// askLine prints a prompt and reads one line. It waits for the line and for
// the signals at the same time. End of input gives the empty string.
func (s *session) askLine(prompt string) (line string, sig os.Signal) {
	fmt.Fprint(s.env.stderr, prompt)
	if !term.IsTerminal(int(s.env.stdin.Fd())) || !term.IsTerminal(int(s.env.stderr.Fd())) {
		// The user does not type the answer here, so end the prompt line. A later
		// error then starts on its own line.
		defer fmt.Fprintln(s.env.stderr)
	}
	ch := make(chan string, 1)
	go func() { ch <- readLine(s.env.stdin) }()
	select {
	case sig := <-s.sigs:
		return "", sig
	case l := <-ch:
		return l, nil
	}
}

// yes reports whether a line is the answer y or yes, in any case.
func yes(line string) bool {
	a := strings.TrimSpace(line)
	return strings.EqualFold(a, "y") || strings.EqualFold(a, "yes")
}

// edit makes the editing copy of the project file, runs the editor on it one time
// and saves the text as it is, valid or not. It returns the exit code of
// masen.
func (s *session) edit(initial []byte) int {
	dir, err := os.MkdirTemp("", "masen-edit-")
	if err != nil {
		return failf(s.env.stderr, "cannot create the editing directory: %s", summary.Escape(err.Error()))
	}
	keep := false

	// This defer is after the stop of the signals that the caller registered, so
	// it runs first. The signals stay caught until the directory is gone. Nothing
	// between MkdirTemp and here can return or panic. Keep it that way, or the
	// directory stays on the disk.
	defer func() {
		if !keep {
			os.RemoveAll(dir)
		}
	}()

	copyPath := filepath.Join(dir, filepath.Base(s.orig.Path))
	if err := writeCopy(copyPath, initial); err != nil {
		return failf(s.env.stderr, "cannot write the editing copy: %s", summary.Escape(err.Error()))
	}

	if code := s.runEditor(copyPath); code != 0 {
		return code
	}
	if sig, ok := s.pending(); ok {
		return s.abort(sig)
	}
	data, err := readCopy(copyPath)
	if errors.Is(err, errUnreadableCopy) {
		keep = true
		return failf(s.env.stderr, "%s; not saved, your text is in %s", summary.Escape(err.Error()), summary.Escape(copyPath))
	}
	if err != nil {
		return failf(s.env.stderr, "%s; %s not changed", summary.Escape(err.Error()), summary.Escape(s.orig.Path))
	}
	if err := project.CheckSize(data); err != nil {
		keep = true
		return failf(s.env.stderr, "%s: %s; not saved, your text is in %s", summary.Escape(s.orig.Path), summary.Escape(err.Error()), summary.Escape(copyPath))
	}
	if bytes.Equal(data, initial) {
		accept := false
		if s.imported {
			line, sig := s.askLine("Imported project file has not been modified. Do you want to use it anyway? [y/N] ")
			if sig != nil {
				return s.abort(sig)
			}
			accept = yes(line)
		}
		if !accept {
			s.say("no changes, %s not saved", summary.Escape(s.orig.Path))
			return 0
		}
	}
	code, kept := s.save(data, copyPath)
	keep = kept
	return code
}

// runEditor runs the editor on the copy and waits for it. It returns 0 if the
// editor succeeds. If not, it returns the exit code of masen.
func (s *session) runEditor(copyPath string) int {
	if sig, ok := s.pending(); ok {
		return s.abort(sig)
	}
	argv, source := editorCommand(s.env.getenv)
	found, err := s.env.lookPath(argv[0])
	if err != nil {
		if source == "default" {
			return failf(s.env.stderr, "editor %q (default) not found: install it or set VISUAL or EDITOR", argv[0])
		}
		return failf(s.env.stderr, "editor %q (from %s) not found: install it or set VISUAL or EDITOR", argv[0], source)
	}
	cmd := &exec.Cmd{
		Path:   found,
		Args:   append(argv, copyPath),
		Stdin:  s.env.stdin,
		Stdout: s.env.stdout,
		Stderr: s.env.stderr,
	}
	if err := cmd.Start(); err != nil {
		return failf(s.env.stderr, "cannot start editor %q: %s", argv[0], summary.Escape(err.Error()))
	}
	got, status := waitEditor(cmd, s.sigs)
	if got != nil {
		return s.abort(got)
	}
	if status != 0 {
		return failf(s.env.stderr, "editor exited with status %d; %s not changed", status, summary.Escape(s.orig.Path))
	}
	return 0
}

// save writes the text to the project file, valid or not. Then it reports the
// first error that the next run reports, with exit code 125. A signal does
// not stop it after it starts. kept is true when the editing copy must stay,
// because it holds the only copy of the text of the user.
func (s *session) save(data []byte, copyPath string) (code int, kept bool) {
	if sig, ok := s.pending(); ok {
		return s.abort(sig), false
	}
	err := s.env.save(s.cfg.Home, s.orig, data)
	var conflict *project.Conflict
	var syncErr *project.SyncError
	switch {
	case err == nil:
	case errors.As(err, &syncErr):
		// The new project file is in place. Report the sync error, then the first check
		// error, if there is one, so that the user sees both.
		code := failf(s.env.stderr, "%s; %s saved, but may not survive a crash", summary.Escape(syncErr.Error()), summary.Escape(s.orig.Path))
		if err := s.checkText(data); err != nil {
			failf(s.env.stderr, "%s: %s; saved", summary.Escape(s.orig.Path), summary.Escape(err.Error()))
		}
		return code, false
	case errors.As(err, &conflict):
		return failf(s.env.stderr, "%s changed while you were editing; your text is in %s", summary.Escape(s.orig.Path), summary.Escape(copyPath)), true
	default:
		return failf(s.env.stderr, "%s; not saved, your text is in %s", summary.Escape(err.Error()), summary.Escape(copyPath)), true
	}
	if err := s.checkText(data); err != nil {
		return failf(s.env.stderr, "%s: %s; saved", summary.Escape(s.orig.Path), summary.Escape(err.Error())), false
	}
	fmt.Fprintf(s.env.stderr, "saved %s\n", summary.Escape(s.orig.Path))
	return 0, false
}

// checkText returns the first error in the text.
func (s *session) checkText(data []byte) error {
	p, err := project.Parse(data, hostFor(s.env.getenv).Variables(s.cfg.Cwd))
	if err != nil {
		return err
	}
	_, err = prepareProject(p, s.cfg.Home, s.cfg.Cwd)
	return err
}

// editEnv holds what edit takes from the process, so that tests can replace
// it. The three files must be *os.File. With another type, exec.Cmd puts a
// pipe between the editor and the terminal. The pipe then takes input that is
// for the question about an unchanged import.
type editEnv struct {
	stdin, stdout, stderr *os.File
	getenv                func(string) string
	lookPath              func(string) (string, error)
	notify                func(chan<- os.Signal, ...os.Signal)
	stopNotify            func(chan<- os.Signal)
	readSource            func(src string) ([]byte, error)
	save                  func(home string, orig project.Original, data []byte) error
}

// defaultEditEnv is the environment of the real process.
func defaultEditEnv() editEnv {
	return editEnv{
		stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr,
		getenv:     os.Getenv,
		lookPath:   exec.LookPath,
		notify:     signal.Notify,
		stopNotify: signal.Stop,
		readSource: source.Reader{}.Read,
		save:       project.Save,
	}
}

// editorCommand returns the editor command line (without the file) and its
// origin: $VISUAL, $EDITOR or default.
func editorCommand(getenv func(string) string) (argv []string, source string) {
	for _, name := range []string{"VISUAL", "EDITOR"} {
		if f := strings.Fields(getenv(name)); len(f) > 0 {
			return f, "$" + name
		}
	}
	return []string{"vi"}, "default"
}

// waitEditor waits for the editor. It drops SIGINT and SIGQUIT, because the
// terminal also sent them to the editor. It forwards SIGTERM and SIGHUP. It
// returns the SIGTERM or SIGHUP that it saw, if any, and the exit status (128
// plus the signal number for an editor that a signal killed).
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
			// The signals in the buffer arrived while the editor ran.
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

// errUnreadableCopy marks a regular editing copy that masen cannot open or
// read. The copy can hold the only text of the user, so masen keeps it.
var errUnreadableCopy = errors.New("cannot read the editing copy")

// readCopy reads the edited copy by path, because editors often replace the
// file and an earlier descriptor can be old. It reads one byte more than the
// size limit, so that CheckSize can find a draft that is too large.
//
// A copy that is not a regular file, such as a link, gives a plain error. A
// regular copy that cannot be opened or read gives errUnreadableCopy.
func readCopy(path string) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		// O_NOFOLLOW makes the open of a link fail, so look at the path itself.
		if st, lerr := os.Lstat(path); lerr == nil && st.Mode().IsRegular() {
			return nil, fmt.Errorf("%w: %w", errUnreadableCopy, err)
		}
		return nil, fmt.Errorf("%s: not a regular file (%v)", path, err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errUnreadableCopy, err)
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: not a regular file", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, 1<<20+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errUnreadableCopy, err)
	}
	return data, nil
}

// readLine reads only the answer to the prompt for an unchanged import. It
// reads one byte at a time up to a newline, so that it does not take later
// input.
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
