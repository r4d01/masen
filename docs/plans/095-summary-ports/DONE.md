# 095-summary-ports: Ports in the summary and dropped connections in the refusals

Status: implemented

## Summary
The summary prints a `Ports:` section after the mounts and before `Network:`. `Refusals` has a `Dropped` field, printed after the proxy entries and before the control entry.

## Changes
internal/summary/summary.go (`Ports:` section, `portLine`), internal/summary/refusals.go (`Dropped`, `droppedReason`), internal/summary/summary_test.go.

## Tests run
- gofmt, `go vet ./...`, with `-tags integration` and `-tags e2e`: clean.
- `go test ./...`: all pass.

## Changelog note
none (hostrun doesn't pass ports or fill `Dropped` yet; 096 does). The summary now always prints `Ports:` with `  none`.

## Deviations from the plan
none

## Follow-ups
096 copies the literal texts into the README.
