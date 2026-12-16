package hostrun

import (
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

	"github.com/r4d01/masen/internal/control"
	"github.com/r4d01/masen/internal/forward"
	"github.com/r4d01/masen/internal/ide"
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
	Bwrap   string // resolved path of bwrap
	Argv    []string
	Files   []*os.File         // data descriptors for bwrap, in order
	Forward *forward.Forwarder // the open exposed ports; nil when there are none; run closes it
	Spec    spec.Spec
	Color   bool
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

func runWith(cfg runConfig, env runEnv) int {
	if cfg.Forward != nil {
		defer cfg.Forward.Close() // safe to repeat
	}
	fail := func(err error) int {
		return failf(env.stderr, "%s", summary.Escape(err.Error()))
	}

	host, sbx, err := control.Pair()
	if err != nil {
		closeFiles(cfg.Files)
		return fail(err)
	}
	// The child's descriptors are closed once, right after the start or on
	// any earlier return.
	closeChild := sync.OnceFunc(func() {
		sbx.Close()
		closeFiles(cfg.Files)
	})
	defer closeChild()
	relay, err := term.Start(env.stdin, env.stdout, env.stderr)
	if err != nil {
		host.Close()
		return fail(err)
	}
	defer relay.Restore()
	l, err := control.NewListener(host, cfg.Spec.IDE != nil) // l owns host from here on
	if err != nil {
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
	var link *ide.Link
	linkDone := make(chan struct{})
	if cfg.Spec.IDE != nil {
		link = ide.NewLink(cfg.Spec.IDE.Port)
		go func() { link.Serve(l.IDE()); close(linkDone) }()
	}
	waited := wait(&cmd)
forward:
	for {
		select {
		case s := <-sigs:
			if sig, ok := s.(syscall.Signal); ok {
				_ = l.SendSignal(sig)
			}
		case <-waited:
			break forward
		}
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

	dropped := 0
	if cfg.Forward != nil {
		cfg.Forward.Close()
		dropped = cfg.Forward.Dropped()
	}
	if link != nil {
		link.Close()
	}
	p.Close()
	// Serve ends with net.ErrClosed when the channel closed first (the
	// sandbox ended) and with http.ErrServerClosed after our Close.
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
		fmt.Fprintf(env.stderr, "masen: proxy: %s\n", summary.Escape(err.Error()))
	}
	l.Close()
	if link != nil {
		<-linkDone
	}

	list, others := p.Refused()
	summary.PrintRefusals(env.stderr, toSummary(list, others, l.Refused(), dropped), cfg.Color)

	state := cmd.ProcessState
	if !started {
		return failf(env.stderr, "the sandbox setup failed (bubblewrap exited with %s before the program started)", describe(state))
	}
	return statusCode(state)
}

func describe(state *os.ProcessState) string {
	if ws, ok := state.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return fmt.Sprintf("signal %d", int(ws.Signal()))
	}
	return fmt.Sprintf("status %d", state.ExitCode())
}

// toSummary maps the proxy's refusals to the summary's, field by field.
func toSummary(list []proxy.Refusal, others, refusedConns, dropped int) summary.Refusals {
	out := make([]summary.Refusal, len(list))
	for i, r := range list {
		out[i] = summary.Refusal{Method: r.Method, Host: r.Host, Port: r.Port, Reason: r.Reason, Count: r.Count}
	}
	return summary.Refusals{List: out, Others: others, Control: refusedConns, Dropped: dropped}
}
