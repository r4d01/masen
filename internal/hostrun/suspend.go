package hostrun

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/r4d01/masen/internal/control"
	"github.com/r4d01/masen/internal/term"
)

const (
	// stopWait is how long masen waits for a stop signal to stop it. If the
	// process group is orphaned, the kernel ignores the signal and no shell can
	// resume masen.
	stopWait = 250 * time.Millisecond
	// contGrace is the extra time to wait for the SIGCONT of a stop that ended
	// while the timer ran.
	contGrace = 100 * time.Millisecond
	// signalSettle is how long masen waits for a signal after SIGCONT in the
	// background. A shell sends SIGTERM and SIGCONT for kill, and Go can pass
	// them on in the other order. If masen stopped again at once, it would keep
	// the SIGTERM pending and the run would stay.
	signalSettle = 100 * time.Millisecond
	// foregroundPoll is the interval at which masen checks for the foreground
	// while it waits there. A shell sends no SIGCONT for fg if it believes that
	// the job runs.
	foregroundPoll = 50 * time.Millisecond
	// reportWait is how long masen waits for the stop report of the program if
	// stdin is not a terminal. A program that already stopped sends no report.
	reportWait = 500 * time.Millisecond
)

// suspend stops masen after the program stopped, for example after Ctrl-Z. It
// returns when masen runs again, and the program runs again too.
//
// It restores the terminal first and then stops the process group of masen, so
// that the shell gets control. After SIGCONT, masen in the foreground sets raw
// mode and resumes the program. In the background, masen stops again and the
// program stays stopped, because the terminal belongs to another group. If a
// signal wakes masen, or if no shell can resume it, the program runs at once in
// the background, so that the signal can end the run.
//
// sigs also receives SIGCONT.
func suspend(relay *term.Relay, l *control.Listener, sigs <-chan os.Signal, waited <-chan struct{}) {
	select {
	case <-waited: // the program ended while the report was on its way
		return
	default:
	}
	relay.Suspend()
	stop := unix.SIGTSTP
	for {
		sig, continued := stopSelf(0, stop, sigs, waited)
		if sig == nil && continued && !relay.Foreground() {
			// A shell sends SIGTERM and SIGCONT for kill, and Go can pass them
			// on in the other order. Wait for a signal, or masen would stop
			// again and keep the SIGTERM pending.
			sig, _ = settle(sigs)
			if sig == nil && !relay.Foreground() && !relay.InputClosed() {
				stop = unix.SIGTTOU
				continue
			}
		}
		switch {
		case sig != nil:
			sendSignal(l, sig)
			runInBackground(relay, l, sigs, waited)
		case relay.Foreground():
			resumeRaw(relay, l)
		default: // the stop had no effect, or the program ended
			runInBackground(relay, l, sigs, waited)
		}
		return
	}
}

// resumeRaw sets raw mode and resumes the program. Call it in the foreground.
func resumeRaw(relay *term.Relay, l *control.Listener) {
	_ = relay.Resume()
	resumeProgram(l)
}

// runInBackground resumes the program, leaves the terminal in its normal mode
// and waits until the program ends or masen is in the foreground. Then it sets
// raw mode. It also returns if the terminal on stdin closes, because masen
// cannot get the foreground then. It forwards signals meanwhile. It never stops
// masen, so a program with a slow shutdown can end the run. It polls for the
// foreground, because a shell sends no SIGCONT for fg if it believes that the
// job runs.
func runInBackground(relay *term.Relay, l *control.Listener, sigs <-chan os.Signal, waited <-chan struct{}) {
	resumeProgram(l)
	ticker := time.NewTicker(foregroundPoll)
	defer ticker.Stop()
	for {
		select {
		case s := <-sigs:
			if s != syscall.SIGCONT {
				sendSignal(l, s)
			}
		case <-l.Stopped():
			resumeProgram(l) // nobody can resume the program otherwise
		case <-waited:
			return
		case <-ticker.C:
			if relay.Foreground() {
				resumeRaw(relay, l)
				return
			}
			if relay.InputClosed() {
				return // no shell can give the terminal back; the program lost it too
			}
		}
	}
}

// resumeProgram continues the full process group of the program. It first
// discards a stop report that the program caused before.
func resumeProgram(l *control.Listener) {
	select {
	case <-l.Stopped():
	default:
	}
	_ = l.SendSignal(unix.SIGCONT)
}

func sendSignal(l *control.Listener, sig os.Signal) {
	if s, ok := sig.(syscall.Signal); ok {
		_ = l.SendSignal(s)
	}
}

// settle waits a short time for a signal other than SIGCONT. It returns early
// with continued true if another SIGCONT arrives.
func settle(sigs <-chan os.Signal) (sig os.Signal, continued bool) {
	timer := time.NewTimer(signalSettle)
	defer timer.Stop()
	select {
	case s := <-sigs:
		return classify(s)
	case <-timer.C:
		return nil, false
	}
}

// classify tells SIGCONT from another signal.
func classify(s os.Signal) (sig os.Signal, continued bool) {
	if s == syscall.SIGCONT {
		return nil, true
	}
	return s, false
}

// queuedSignal returns a signal other than SIGCONT that is already waiting. It
// discards each SIGCONT that is already waiting, because it belongs to an old
// stop.
func queuedSignal(sigs <-chan os.Signal) os.Signal {
	for {
		select {
		case s := <-sigs:
			if s != syscall.SIGCONT {
				return s
			}
		default:
			return nil
		}
	}
}

// stopSelf sends stop to the process pid (0 is the process group of masen)
// and waits until masen runs again. It returns a signal other than SIGCONT
// that arrived, or continued true if SIGCONT arrived. It returns both zero if
// the stop had no effect or if the program ended.
func stopSelf(pid int, stop unix.Signal, sigs <-chan os.Signal, waited <-chan struct{}) (sig os.Signal, continued bool) {
	if s := queuedSignal(sigs); s != nil {
		return s, false
	}
	_ = unix.Kill(pid, stop)
	timer := time.NewTimer(stopWait)
	defer timer.Stop()
	select {
	case s := <-sigs:
		return classify(s)
	case <-waited:
		return nil, false
	case <-timer.C:
		// A stop that lasted longer than the timer shows as a timer that fires
		// together with SIGCONT. Wait a short time for SIGCONT before masen
		// assumes that no stop happened.
		timer.Reset(contGrace)
		select {
		case s := <-sigs:
			return classify(s)
		case <-timer.C:
			return nil, false
		}
	}
}

// suspendRedirected handles Ctrl-Z if stdin is not a terminal. It stops the
// process group of the program first and then masen. The program cannot ignore
// SIGSTOP, so masen stops after reportWait even if no report comes. A process
// in a different process group can continue. A signal during the wait does not
// stop masen: masen forwards it and resumes the program, so that the signal
// can end the run.
//
// masen stops only itself, because the other programs of the pipeline got the
// Ctrl-Z too. It sends SIGTTOU and not SIGTSTP, because masen catches SIGTSTP
// and Go then never gives the signal its default action again. The kernel
// ignores SIGTTOU if no shell can resume masen. After SIGCONT, from fg or bg,
// masen resumes the program. The program never needs the terminal, so it also
// runs after bg.
func suspendRedirected(l *control.Listener, tstp <-chan os.Signal, sigs <-chan os.Signal, waited <-chan struct{}) {
	_ = l.SendSignal(unix.SIGSTOP)
	timer := time.NewTimer(reportWait)
	defer timer.Stop()
wait:
	for {
		select {
		case <-l.Stopped():
			break wait
		case <-timer.C:
			break wait
		case <-waited:
			return
		case s := <-sigs:
			if s != syscall.SIGCONT {
				sendSignal(l, s)
				resumeProgram(l)
				return
			}
		}
	}
	// Discard a Ctrl-Z from the wait, or masen would stop again after fg.
	select {
	case <-tstp:
	default:
	}
	sig, _ := stopSelf(unix.Getpid(), unix.SIGTTOU, sigs, waited)
	if sig != nil {
		sendSignal(l, sig)
	}
	resumeProgram(l)
}

// stopIgnored reports whether the launcher of masen ignores SIGTSTP. It reads
// the mask of ignored signals, because signal.Ignored does not report SIGTSTP.
// Call it before masen subscribes to the signal.
func stopIgnored() bool {
	f, err := os.Open("/proc/self/status")
	if err != nil {
		return false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if mask, ok := strings.CutPrefix(sc.Text(), "SigIgn:"); ok {
			v, err := strconv.ParseUint(strings.TrimSpace(mask), 16, 64)
			return err == nil && v&(1<<(unix.SIGTSTP-1)) != 0
		}
	}
	return false
}

// stopWhileWaiting stops masen on each Ctrl-Z after the program ended. No
// program group is left, so it does not wait for a report. It returns a
// function that ends the goroutine and waits for it. Signals other than
// SIGCONT are not forwarded, because the program ended.
func stopWhileWaiting(tstp <-chan os.Signal, sigs <-chan os.Signal) (end func()) {
	quit := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		for {
			select {
			case <-tstp:
				// A signal that waits in sigs must not cancel the stop.
				for queuedSignal(sigs) != nil {
				}
				stopSelf(unix.Getpid(), unix.SIGTTOU, sigs, nil)
			case <-quit:
				return
			}
		}
	}()
	return func() {
		close(quit)
		<-finished
	}
}
