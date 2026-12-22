package hostrun

import (
	"os"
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
)

// suspend stops masen after the program stopped, for example after Ctrl-Z. It
// returns when masen runs again, and the program runs again too.
//
// It restores the terminal first and then stops the process group of masen, so
// that the shell gets control. If a signal wakes masen, masen forwards it and
// resumes the program before it uses the terminal, so that the signal can end
// the run. If masen is in the background, it stops again and does not set raw
// mode, because the terminal belongs to another group.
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
		sig, continued := stopSelf(stop, sigs, waited)
		if sig != nil {
			sendSignal(l, sig)
			break
		}
		if !continued || relay.Foreground() {
			break
		}
		select {
		case sig = <-sigs:
			sendSignal(l, sig)
		case <-time.After(signalSettle):
		}
		if sig != nil {
			break
		}
		stop = unix.SIGTTOU
	}
	// After a signal in the background, the terminal stays in its normal mode.
	// Setting raw mode there would stop masen again, and the signal must be
	// able to end the run.
	if relay.Foreground() {
		_ = relay.Resume()
	}
	resumeProgram(l)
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

// stopSelf sends stop to the process group of masen and waits until masen runs
// again. It returns a signal other than SIGCONT that arrived, or continued
// true if SIGCONT arrived. It returns both zero if the stop had no effect or if
// the program ended.
func stopSelf(stop unix.Signal, sigs <-chan os.Signal, waited <-chan struct{}) (sig os.Signal, continued bool) {
	for { // a signal that is already queued comes first; an old SIGCONT is not news
		select {
		case s := <-sigs:
			if s != syscall.SIGCONT {
				return s, false
			}
			continue
		default:
		}
		break
	}
	_ = unix.Kill(0, stop)
	timer := time.NewTimer(stopWait)
	defer timer.Stop()
	for {
		select {
		case s := <-sigs:
			if s == syscall.SIGCONT {
				return nil, true
			}
			return s, false
		case <-waited:
			return nil, false
		case <-timer.C:
			// A real stop shows as a timer that fires together with SIGCONT.
			// Wait a short time for it before masen assumes that no stop happened.
			timer.Reset(contGrace)
			select {
			case s := <-sigs:
				if s == syscall.SIGCONT {
					return nil, true
				}
				return s, false
			case <-timer.C:
				return nil, false
			}
		}
	}
}
