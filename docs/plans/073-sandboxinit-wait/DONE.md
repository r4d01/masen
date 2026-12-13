# 073-sandboxinit-wait: sandboxinit exit status and dropped errors

Status: implemented

## Summary
`sandboxinit` takes the program's exit code from a local `statusCode` with a checked type assertion. Every deliberately dropped error is now explicit (`_ =`) with a one-line reason. Exit codes are unchanged.

## Changes
internal/sandboxinit/sandboxinit.go, relay.go, sandboxinit_test.go. `syscall.Kill` became `unix.Kill`; `syscall` remains for `SysProcAttr` and `WaitStatus`.

## Tests run
gofmt, go vet (plain, integration, e2e tags): clean. `go test ./...`: ok. `go test -count=20 -tags integration ./internal/sandboxinit`: ok. `go test -tags e2e ./e2e`: ok. Race runs in CI only.

## Changelog note
none

## Deviations from the plan
None. `integration_test.go` needed no change. `syscall` is still imported for the checked `syscall.WaitStatus` assertion.

## Follow-ups
none
