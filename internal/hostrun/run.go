package hostrun

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/r4d01/masen/internal/control"
	"github.com/r4d01/masen/internal/proxy"
	"github.com/r4d01/masen/internal/spec"
	"github.com/r4d01/masen/internal/summary"
	"github.com/r4d01/masen/internal/term"
)

// doneWait is how long run waits for the control channel to close after
// bubblewrap has exited. A grandchild that kept the sandbox end open could
// otherwise hold masen back.
const doneWait = 2 * time.Second

// runConfig is everything the run entry point needs. run owns Files and must
// close them.
type runConfig struct {
	Bwrap string // resolved path of bwrap
	Argv  []string
	Files []*os.File // data descriptors for bwrap, in order
	Spec  spec.Spec
	Color bool
}

// runEnv holds what run takes from the process, so tests can replace it.
type runEnv struct {
	stdin, stdout, stderr *os.File
	resolver              proxy.Resolver
	notify                func(chan<- os.Signal, ...os.Signal)
	stopNotify            func(chan<- os.Signal)
}

// run starts the sandbox and returns masen's exit code.
func run(cfg runConfig) int {
	return runWith(cfg, runEnv{
		stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr,
		resolver:   net.DefaultResolver,
		notify:     signal.Notify,
		stopNotify: signal.Stop,
	})
}

func closeFiles(files []*os.File) {
	for _, f := range files {
		f.Close()
	}
}

func runWith(cfg runConfig, env runEnv) (code int) {
	fail := func(err error) int {
		fmt.Fprintf(env.stderr, "masen: %s\n", summary.Escape(err.Error()))
		return 125
	}

	host, sbx, err := control.Pair()
	if err != nil {
		closeFiles(cfg.Files)
		return fail(err)
	}
	relay, err := term.Start(env.stdin, env.stdout, env.stderr)
	if err != nil {
		host.Close()
		sbx.Close()
		closeFiles(cfg.Files)
		return fail(err)
	}
	defer relay.Restore()
	defer func() {
		if r := recover(); r != nil {
			relay.Restore()
			panic(r)
		}
	}()
	l, err := control.NewListener(host) // l owns host from here on
	if err != nil {
		sbx.Close()
		closeFiles(cfg.Files)
		return fail(err)
	}
	p := proxy.New(cfg.Spec.Allow, env.resolver)
	serveErr := make(chan error, 1)
	go func() { serveErr <- p.Serve(l) }()

	// Subscribe before bwrap starts, so a signal can't kill masen between
	// the start and the forwarding.
	sigs := make(chan os.Signal, 8)
	env.notify(sigs, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	defer env.stopNotify(sigs)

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
	sbx.Close()
	closeFiles(cfg.Files)
	if startErr != nil {
		p.Close()
		<-serveErr
		l.Close()
		relay.Stop()
		return fail(startErr)
	}

	fwdDone := make(chan struct{})
	fwdStopped := make(chan struct{})
	go func() {
		defer close(fwdStopped)
		for {
			select {
			case s := <-sigs:
				if us, ok := s.(syscall.Signal); ok {
					_ = l.SendSignal(unix.Signal(us))
				}
			case <-fwdDone:
				return
			}
		}
	}()

	waitErr := cmd.Wait()
	close(fwdDone)
	<-fwdStopped
	_ = waitErr // the status comes from ProcessState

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

	p.Close()
	// Serve ends with net.ErrClosed when the channel closed first (the
	// sandbox ended) and with http.ErrServerClosed after our Close.
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
		fmt.Fprintf(env.stderr, "masen: proxy: %s\n", summary.Escape(err.Error()))
	}
	l.Close()

	list, others := p.Refused()
	sl, others := toSummary(list, others, l.Refused())
	summary.PrintRefusals(env.stderr, sl, others, cfg.Color)

	state := cmd.ProcessState
	if !started {
		fmt.Fprintf(env.stderr, "masen: the sandbox setup failed (bubblewrap exited with %s before the program started)\n", describe(state))
		return 125
	}
	return exitCode(state, started)
}

func describe(state *os.ProcessState) string {
	if ws, ok := state.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return fmt.Sprintf("signal %d", int(ws.Signal()))
	}
	return fmt.Sprintf("status %d", state.ExitCode())
}

// exitCode is masen's exit code: 125 if the sandbox never started, else the
// status of bwrap (128+N if it was killed by signal N).
func exitCode(state *os.ProcessState, started bool) int {
	if !started {
		return 125
	}
	if ws, ok := state.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal())
	}
	return state.ExitCode()
}

// connRefusedReason describes the control listener's refusals.
const connRefusedReason = "connection from the sandbox refused (invalid descriptor or over 256 open connections)"

// maxListed is the longest refusal list summary.PrintRefusals prints whole.
// It matches summary's own cap, which summary doesn't export.
const maxListed = 100

// toSummary maps the proxy's refusals to the summary's, field by field. The
// control listener's count becomes its own last entry (method "-") when
// non-zero, so it isn't mixed into the proxy's "others" count. The result has
// at most maxListed entries, so PrintRefusals never cuts the control entry:
// proxy entries that don't fit are dropped from the end and their counts are
// added to others.
func toSummary(list []proxy.Refusal, others, refusedConns int) ([]summary.Refusal, int) {
	room := maxListed
	if refusedConns > 0 {
		room--
	}
	if len(list) > room {
		for _, r := range list[room:] {
			others += r.Count
		}
		list = list[:room]
	}
	out := make([]summary.Refusal, 0, len(list)+1)
	for _, r := range list {
		out = append(out, summary.Refusal{Method: r.Method, Host: r.Host, Port: r.Port, Reason: r.Reason, Count: r.Count})
	}
	if refusedConns > 0 {
		out = append(out, summary.Refusal{Method: "-", Host: "control channel", Reason: connRefusedReason, Count: refusedConns})
	}
	return out, others
}
