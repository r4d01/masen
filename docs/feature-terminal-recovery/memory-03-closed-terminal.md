# 03-closed-terminal: memory

## Done
- relay.go: hostPTY.hangup, copyIn/copyOut call it, InputClosed, copyWinsize uses SyscallConn.
- suspend.go: InputClosed stops the wait for the foreground.
- Tests (integration and e2e), manual page, openPTY master O_NONBLOCK in e2e harness.
## Next
- Review by the main session, merge.
## Decisions and open questions
- Harness change outside Touches: e2e/harness_test.go openPTY (master non-blocking) so that Close of a test master really closes it.
## Parked ideas
- A stdout-only terminal that closes while the program is silent is found at the next write only.
