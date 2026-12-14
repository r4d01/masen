# 097-e2e-ports: End-to-end tests for exposed ports

Status: implemented

## Summary
End-to-end tests for `--port` and the profile's `ports`, with a small echo helper, plus two README fixes.

## Changes
- e2e/testdata/portecho/main.go (new): listens on its argument, prints `listening`, echoes connections.
- e2e/ports_test.go (new): `TestPortFlagAddresses` (127.0.0.1, ::1 only, 0.0.0.0), `TestPortProfileSummary`, `TestPortHostPortFreedAfterExit`, `TestPortRefusals` (five refusals), `TestPortProgramDoesNotListen`. The helper is built in the test file; the test waits for the `listening` line, never a sleep.
- README.md: removed the stale `bwrap --unshare-all ...` line from the summary example; the two port-address sentences now say "not loopback".

## Tests run
- gofmt, go vet (plain, integration, e2e): clean.
- `go test ./...`: pass. `go test -tags integration ./internal/...`: pass.
- `go test -tags e2e ./e2e -count=1`: pass.
- `go test -tags e2e ./e2e -count=1 -run TestPort -v`: all pass, no case skipped (this host has an IPv6 loopback).

## Changelog note
none

## Deviations from the plan
None.

## Follow-ups
None.
