# 076-hostrun-child-wait: one wait pattern for bwrap and the editor

Status: implemented

## Summary
`runWith` and `waitEditor` now wait with `cmd.Wait()` in a goroutine (`wait`) and handle signals in one `select`. One `statusCode` turns a process state into an exit code. `signalName` is replaced by `unix.SignalName`.

## Changes
- internal/hostrun/wait.go, wait_test.go (new): `wait`, `statusCode`, `TestStatusCode`.
- internal/hostrun/run.go: select loop, no forwarding goroutine, `exitCode` removed.
- internal/hostrun/session.go: `waitEditor` rewritten, `signalName` removed.
- internal/hostrun/run_test.go: exit-code test and `finished` moved to wait_test.go.
- internal/hostrun/edit_integration_test.go: uses `unix.SignalName`.

## Tests run
- gofmt, go vet (plain, integration, e2e tags): clean.
- go test ./...: pass.
- go test -tags integration -count=20 ./internal/hostrun: pass.
- go test -tags integration ./internal/...: pass.
- go test -tags e2e ./e2e: pass.
- Race and govulncheck not run (CI).

## Changelog note
none

## Deviations from the plan
- edit_integration_test.go is not listed under Touches; it called `signalName`, so it needed the one-line change.
- The "not started gives 125" case is dropped from the tests: `statusCode` no longer takes `started`; `runWith` returns 125 itself.

## Follow-ups
none
