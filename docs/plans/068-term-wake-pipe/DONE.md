# 068-term-wake-pipe: fix term closing masen's stdin

Status: implemented

## Summary
When stdout or stderr was a terminal but stdin was not, `Stop` closed file descriptor 0 twice. The stop pipe is now a `wakePipe` type whose nil or zero value means "not open".

## Changes
- `internal/term/wakepipe.go` (new): `wakePipe` with `Fd`, `Wake`, `Close` (nil-safe, idempotent).
- `internal/term/relay.go`: uses `wake *wakePipe`; removed `stopPipeR/W`, `closePipe`, `active` (now `master != nil`); `restoreMu` renamed `restoreOnce`.
- `internal/term/term_integration_test.go`: regression test (fails on main, passes now).

## Tests run
- gofmt, `go vet` (plain, integration, e2e tags): clean.
- `go test ./...`: pass.
- `go test -tags integration -count=20 ./internal/term`: pass.
- `go test -tags e2e ./e2e`: pass.
- Race: CI only. govulncheck not run.

## Changelog note
Fixed: with piped stdin and a terminal on stdout or stderr, masen no longer closes its own standard input on exit.

## Deviations from the plan
The wake pipe is also `O_NONBLOCK`, so `Wake` never blocks on a full pipe (the plan says to ignore `EAGAIN`, which needs this).

## Follow-ups
none
