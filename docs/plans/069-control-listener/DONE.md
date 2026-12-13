# 069-control-listener: Control listener simplification

Status: implemented

## Summary
`Listener` ends its read loop with one channel (`done`), `Accept` has one `select` plus a drain, `gotStart` is local to `readLoop`, and one helper `unixConn` replaces four file-to-`*net.UnixConn` conversions.

## Changes
internal/control/host.go, sandbox.go, unixconn.go (new).

## Tests run
gofmt, go vet (plain, integration), go test ./internal/control, go test -tags integration -count=20 ./internal/control: pass. e2e: see report.

## Changelog note
none

## Deviations from the plan
None. integration_test.go needed no change.

## Follow-ups
none
