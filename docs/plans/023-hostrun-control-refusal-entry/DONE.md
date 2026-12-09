# 023-hostrun-control-refusal-entry: Never drop the control channel's refusal entry

Status: implemented

## Summary
`toSummary` now reserves a slot for the `- control channel` entry (kept last) so the list passed to `PrintRefusals` never exceeds 100 entries. Proxy entries that don't fit are dropped from the end and their `Count`s are added to `others`.

## Changes
- internal/hostrun/run.go: `toSummary` and new constant `maxListed`.
- internal/hostrun/run_test.go: three new tests (100 entries + control count, 99 + control, 100 without control).

## Tests run
- `gofmt -l internal`, `go vet ./internal/hostrun`: clean.
- `go test ./...`: all pass.
- `go test -tags integration -count=20 ./...`: all pass.
- Lint tool (golangci-lint/staticcheck) is not installed locally; only gofmt and vet were run. Race runs in CI only.

## Changelog note
The "control channel" refusal entry is no longer lost from the after-run list when a sandbox floods the proxy with 100 or more distinct refusals.

## Deviations from the plan
None. The control entry stays last (slot reserved), so its position is unchanged.

## Follow-ups
None.
