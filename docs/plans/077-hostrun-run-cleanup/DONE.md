# 077-hostrun-run-cleanup: runWith cleans up in one place

Status: implemented

## Summary
`runWith` closes the child's descriptors (`sbx`, `cfg.Files`) through one `sync.OnceFunc` deferred right after `control.Pair`, and calls it right after `cmd.Start`. The error paths before `Start` just return. The `recover`/re-panic block is gone; the deferred `relay.Restore()` runs while a panic unwinds. The unused named result `code` was dropped.

## Changes
- internal/hostrun/run.go

## Tests run
- gofmt, `go vet` (plain, integration, e2e tags): clean
- `go test ./...`: pass
- `go test -tags integration -count=20 ./internal/hostrun`: pass
- `go test -tags integration ./internal/...`: pass
- `go test -tags e2e ./e2e`: pass

## Changelog note
none

## Deviations from the plan
None. No test changes were needed.

## Follow-ups
None.
