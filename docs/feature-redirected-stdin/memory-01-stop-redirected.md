# 01-stop-redirected: memory

## Done
- init always reports stops; host suspendRedirected (SIGSTOP to program, 500 ms wait, then SIGTTOU to self).
- e2e tests TestRedirected*, manual section, two integration tests updated.

## Next
- Wait for review; then merge steps.

## Decisions and open questions
- Self-stop uses SIGTTOU, not SIGTSTP: after Notify, Go never restores the default action of SIGTSTP.

## Parked ideas
none
