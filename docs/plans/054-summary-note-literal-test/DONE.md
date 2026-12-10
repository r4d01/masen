# 054-summary-note-literal-test: literal note strings in the summary test

Status: implemented

## Summary
The `dev` note test in internal/summary/summary_test.go now compares against two string literals (`wantDevNote`, `wantBlockNote`) instead of `devNote` and `blockNote`. summary.go is unchanged.

## Changes
- internal/summary/summary_test.go

## Tests run
- `go vet ./internal/summary && go test ./internal/summary`: ok; gofmt clean.
- Checked by hand: changing the wording of `devNote` in summary.go, then of `blockNote`, made the tests fail each time. Both changes were reverted.

## Changelog note
none

## Deviations from the plan
None.

## Follow-ups
None.
