# 081-refusals-struct: summary.Refusals

Status: implemented

## Summary
`summary.PrintRefusals(w, Refusals{List, Others, Control}, color)` now owns the 100-entry cap and prints the control-channel entry. `hostrun.toSummary` is a plain field mapping.

## Changes
- internal/summary/refusals.go: `Refusals` type, `controlReason` constant, cap adds the cut entries' counts, shared `printEntry`.
- internal/summary/summary_test.go: tests for the cap, `Control` with a full list, `Control` alone, and all fields empty.
- internal/hostrun/run.go: `maxListed` and `connRefusedReason` removed; `toSummary` maps fields.
- internal/hostrun/run_test.go: cap tests replaced by mapping tests.
- internal/proxy/refusals.go: comment on `maxRefusals`.

## Tests run
gofmt, `go vet` (plain, integration, e2e), `go test ./...`, `go test -tags integration ./internal/...`, `go test -count=20 -tags integration ./internal/hostrun`, `go test -tags e2e ./e2e`: all pass. govulncheck and -race not run (CI).

## Changelog note
With 100 or more refused proxy entries and refused control-channel connections, the list now shows 100 proxy entries plus the control entry (before: 99 plus the control entry), and `and N more` counts requests.

## Deviations from the plan
None. The `Count: 1` change in `TestRefusals` was applied to the entries of the new cap tests (Count 2), since the old 150-entry loop moved into them.

## Follow-ups
None.
