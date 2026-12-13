# 075-no-doc-references-in-code: No references to design documents in code

Status: implemented

## Summary
Removed every reference to the design documents from Go code, comments and tests.

## Changes
- internal/spec/types.go, internal/summary/warning.go, e2e/filesystem_test.go: comments rewritten on their own terms.
- internal/summary/summary_test.go: `TestWarningMatchesVision` replaced by `TestWarningText` (literal comparison, no file read).

## Tests run
- gofmt, go vet (plain, integration, e2e): clean.
- go test ./...: pass.
- go test -tags e2e ./e2e: pass.
- The grep from the plan finds nothing.

## Changelog note
none

## Deviations from the plan
None.

## Follow-ups
None.
