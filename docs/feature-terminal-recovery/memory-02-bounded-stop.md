# 02-bounded-stop: memory

## Done
- Stop waits at most drainTime (1.5 s) for the output copiers; a blocked host write stays in its goroutine.
- hostrun collects the messages after the run and writes them in one step, 0.5 s limit, only if stderr is a terminal.
- Tests in e2e/terminals_test.go and internal/term/separate_integration_test.go; manual pages updated.

## Next
- Review and merge by the main session.

## Decisions and open questions
- Race detector does not run on this machine.

## Parked ideas
- None.
