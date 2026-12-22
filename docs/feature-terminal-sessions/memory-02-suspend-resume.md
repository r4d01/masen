# 02-suspend-resume: memory

## Done
- term.Relay: Suspend, Resume, Suspendable, Foreground.
- hostrun/suspend.go and the Stopped case in the run loop.
- e2e/suspend_test.go, relay integration tests, manual section.

## Next
- Review by the caller, then merge.

## Decisions and open questions
- SIGCONT goes into the same signal channel as the other signals, so SIGTERM comes before it.
- In the background, masen waits 100 ms for a signal after SIGCONT before it stops again (kill %1 race).
- After a signal in the background, the terminal stays cooked and the program is not suspendable again; a later stop report is answered with SIGCONT.
- Listener.Stops() has only test callers; removal is advised.

## Parked ideas
