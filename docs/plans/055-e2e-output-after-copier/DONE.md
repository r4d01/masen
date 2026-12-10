# 055-e2e-output-after-copier: e2e output read after the copier finished

Status: implemented

## Summary
`withPTY` and the starter tests no longer read the pseudo-terminal output while the copier goroutine may still write.

## Changes
- e2e/harness_test.go: on the 5 s timeout, `withPTY` closes the master and waits for `done` before `buf.String()`.
- e2e/starters_test.go: `startTerm` keeps the `done` channel; new `finish(t)` closes the slave, waits for the copier (closing the master after 5 s), and returns the output. Used after `wait` for the saved line, the cancel line and every exit-code or timeout failure message. In `TestStartEsc` the termios check runs before `finish` (it needs the open slave). `startAwait` still polls `output()` (locked `procBuf`). The cleanup is unchanged and safe after `finish`.

## Tests run
- `go vet ./... && go vet -tags e2e ./...`, gofmt: clean.
- `go test -tags e2e ./e2e/`: ok.
- `go test -tags e2e -count=5 -run 'TestStart|TestProc|TestSmoke|TestDev' ./e2e/`: ok.
- `-race` not run (arm64).

## Race impossible by construction
`buf.String()` in the final-output paths is reached only after `<-done` (copier returned), in both the normal and the timeout path (the master is closed first, which ends `io.Copy`). `procBuf` stays lock-protected for polling during the run.

## Changelog note
none

## Deviations from the plan
None.

## Follow-ups
None.
