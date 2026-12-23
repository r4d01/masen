package hostrun

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"syscall"
	"time"

	xterm "golang.org/x/term"

	"github.com/r4d01/masen/internal/control"
	"github.com/r4d01/masen/internal/escape"
	"github.com/r4d01/masen/internal/forward"
	"github.com/r4d01/masen/internal/proxy"
	"github.com/r4d01/masen/internal/spec"
	"github.com/r4d01/masen/internal/summary"
	"github.com/r4d01/masen/internal/term"
)

// doneWait is the time that run waits for the control channel to close after
// bubblewrap exits. Without it, a grandchild that kept the sandbox end open
// could hold masen back.
const doneWait = 2 * time.Second

// messageWait is the time that run waits to write its messages after the run
// to a terminal. A paused terminal must not hold masen back.
const messageWait = 500 * time.Millisecond

// runConfig is everything that the run entry point needs. run owns Files and
// must close them.
type runConfig struct {
	Bwrap   string // resolved path of bwrap
	Argv    []string
	Files   []*os.File         // data descriptors for bwrap, in order
	Forward *forward.Forwarder // the open exposed ports, or nil; run closes it. forward.Listen(nil) returns an active, empty forwarder
	Spec    spec.Spec
	Color   bool
}

// runEnv holds what run takes from the process, so that tests can replace it.
type runEnv struct {
	stdin, stdout, stderr *os.File
	resolver              proxy.Resolver
	notify                func(chan<- os.Signal, ...os.Signal)
	stopNotify            func(chan<- os.Signal)
	listen                func(*os.File) (*control.Listener, error)
}

// run starts the sandbox and returns the exit code of masen.
func run(cfg runConfig) int {
	return runWith(cfg, runEnv{
		stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr,
		resolver:   net.DefaultResolver,
		notify:     signal.Notify,
		stopNotify: signal.Stop,
		listen:     control.NewListener,
	})
}

func closeFiles(files []*os.File) {
	for _, f := range files {
		f.Close()
	}
}

func runWith(cfg runConfig, env runEnv) int {
	if cfg.Forward != nil {
		defer cfg.Forward.Close() // it is safe to repeat
	}
	fail := func(err error) int {
		return failf(env.stderr, "%s", escape.String(err.Error()))
	}

	host, sbx, err := control.Pair()
	if err != nil {
		closeFiles(cfg.Files)
		return fail(err)
	}
	// Close the descriptors of the child once: right after the start, or on any
	// earlier return.
	closeChild := sync.OnceFunc(func() {
		sbx.Close()
		closeFiles(cfg.Files)
	})
	defer closeChild()
	// Subscribe before raw mode starts, so that a signal cannot kill masen while
	// the terminal is still raw. Subscribe also before bwrap starts, so that a
	// signal cannot kill masen between the start and the forwarding.
	sigs := make(chan os.Signal, 8)
	env.notify(sigs, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT, syscall.SIGCONT)
	defer env.stopNotify(sigs)

	relay, err := term.Start(env.stdin, env.stdout, env.stderr)
	if err != nil {
		host.Close()
		return fail(err)
	}
	// With stdin that is not a terminal, masen does the job control itself.
	tstp := make(chan os.Signal, 1)
	redirected := relay.InputRedirected()
	// A launcher can ignore SIGTSTP. Catching it would replace that choice.
	catchStop := redirected && !stopIgnored()
	if catchStop {
		env.notify(tstp, syscall.SIGTSTP)
		defer env.stopNotify(tstp)
	}
	defer relay.Stop()         // also restores the terminal; it is safe to repeat
	l, err := env.listen(host) // l owns host from here
	if err != nil {
		return fail(err)
	}
	p := proxy.New(cfg.Spec.Allow, env.resolver)
	serveErr := make(chan error, 1)
	go func() { serveErr <- p.Serve(l) }()

	cmd := exec.Cmd{
		Path:        cfg.Bwrap,
		Args:        append([]string{"bwrap"}, cfg.Argv...),
		Stdin:       relay.Stdin(),
		Stdout:      relay.Stdout(),
		Stderr:      relay.Stderr(),
		ExtraFiles:  append([]*os.File{sbx}, cfg.Files...),
		SysProcAttr: &syscall.SysProcAttr{Setpgid: true},
	}
	startErr := cmd.Start()
	closeChild()
	if startErr != nil {
		p.Close()
		<-serveErr
		l.Close()
		relay.Stop()
		return fail(startErr)
	}

	if cfg.Forward != nil {
		cfg.Forward.Serve(func(port uint16, conn *os.File) error {
			return l.SendInbound(control.Inbound{Port: port, Conn: conn})
		})
	}
	waited := wait(&cmd)
forward:
	for {
		select {
		case s := <-sigs:
			// With a terminal on stdin, SIGCONT belongs to suspend. With
			// redirected stdin, it resumes a program that stopped itself.
			if s != syscall.SIGCONT || redirected {
				sendSignal(l, s)
			}
		case <-tstp:
			suspendRedirected(l, tstp, sigs, waited)
		case <-l.Stopped():
			if redirected {
				continue // a program that stopped itself stays stopped
			}
			if relay.Suspendable() && relay.IsControlling() {
				suspend(relay, l, sigs, waited)
			} else {
				resumeProgram(l) // nobody can resume masen: no raw mode, or no job control on stdin
			}
		case <-waited:
			break forward
		}
	}

	// Go does not restore the default action of SIGTSTP, so masen must still
	// stop on Ctrl-Z until it exits. The goroutine ends before runWith returns.
	if catchStop {
		stopStandby := stopWhileWaiting(tstp, sigs)
		defer stopStandby()
	}

	timer := time.NewTimer(doneWait)
	select {
	case <-l.Done():
	case <-timer.C:
	}
	timer.Stop()
	started := false
	select {
	case <-l.Started():
		started = true
	default:
	}

	relay.Stop()

	var msgs bytes.Buffer
	dropped := 0
	if cfg.Forward != nil {
		cfg.Forward.Close()
		dropped = cfg.Forward.Dropped()
	}
	p.Close()
	// Serve ends with net.ErrClosed when the channel closed first (the sandbox
	// ended). It ends with http.ErrServerClosed after our Close.
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
		fmt.Fprintf(&msgs, "masen: proxy: %s\n", escape.String(err.Error()))
	}
	l.Close()

	list, others := p.Refused()
	summary.PrintRefusals(&msgs, toSummary(list, others, l.Refused(), dropped), cfg.Color)

	state := cmd.ProcessState
	var code int
	if started {
		code = statusCode(state)
	} else {
		code = failf(&msgs, "the sandbox setup failed (bubblewrap exited with %s before the program started)", describe(state))
	}
	writeMessages(env.stderr, msgs.Bytes())
	return code
}

// writeMessages writes the messages after the run in one step. If w is a
// terminal, it waits a maximum of messageWait: a paused terminal blocks the
// write, and the blocked goroutine ends with the process. For a pipe or a
// file, it waits for the write.
func writeMessages(w *os.File, msgs []byte) {
	if len(msgs) == 0 {
		return
	}
	if !xterm.IsTerminal(int(w.Fd())) {
		_, _ = w.Write(msgs)
		return
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = w.Write(msgs)
	}()
	timer := time.NewTimer(messageWait)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
	}
}

func describe(state *os.ProcessState) string {
	if ws, ok := state.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return fmt.Sprintf("signal %d", int(ws.Signal()))
	}
	return fmt.Sprintf("status %d", state.ExitCode())
}

// toSummary maps the refusals of the proxy to the refusals of the summary,
// field by field.
func toSummary(list []proxy.Refusal, others, refusedConns, dropped int) summary.Refusals {
	out := make([]summary.Refusal, len(list))
	for i, r := range list {
		out[i] = summary.Refusal{Method: r.Method, Host: r.Host, Port: r.Port, Reason: r.Reason, Count: r.Count}
	}
	return summary.Refusals{List: out, Others: others, Control: refusedConns, Dropped: dropped}
}
