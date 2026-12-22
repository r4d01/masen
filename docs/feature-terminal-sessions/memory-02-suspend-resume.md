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
- After a signal in the background, masen runs the program, polls for the foreground every 50 ms and then sets raw mode; it never stops again there.
- Listener.Stops() is removed.

## Parked ideas
