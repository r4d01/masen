# 029-term-stop-blocked-write: Relay.Stop with a blocked input write

Status: implemented

## Summary
`Relay.Stop` sets a write deadline in the past on the pty master after closing the stop pipe and before waiting for the input copier, so a copier blocked writing to a full input queue ends and `Stop` returns. Undelivered input is dropped.

## Changes
- internal/term/relay.go: `SetWriteDeadline(time.Now())` in `stop`, comments on the bound of each wait.
- internal/term/term_integration_test.go: `TestRelayStopWithFullInputQueue`.

## Tests run
- `go test -tags integration -count=20 ./...`: all packages ok.
- `go test -count=1 ./...`: ok. `go vet -tags integration ./...` and `gofmt -l`: clean.
- With the fix line disabled the new test hangs (Stop never returns), so it detects the bug.
- golangci-lint is not installed locally; Lint and Race (CI only) not run.

## Changelog note
Fixed: masen no longer hangs on exit, leaving the terminal in raw mode, when the program stopped reading its input.

## Deviations from the plan
None. The master was already in Go's poller; pty.go is unchanged.

## Follow-ups
If the new test ever fails, its deferred `r.Stop()` hangs after the 2 s failure message, so the failure shows as a package timeout.
