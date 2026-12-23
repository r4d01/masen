# 04-stop-after-run: memory

## Done
- stopWhileWaiting (suspend.go) stops masen on Ctrl-Z after the main loop; run.go starts it and ends it before return.
- suspendRedirected drops a second Ctrl-Z from tstp before the stop of masen.
- Tests: e2e TestRedirectedCtrlZAfterRun, TestRedirectedSecondCtrlZDuringWait, SIGTERM check; term tests for destinations and non-EIO write error.

## Next
Ask the user to review, then merge.

## Decisions and open questions
- The wait before the post-run test is a fixed 300 ms, because no state shows the blocked write.

## Parked ideas
none
