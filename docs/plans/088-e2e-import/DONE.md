# 088-e2e-import: End-to-end tests for --import

Status: implemented

## Summary
New e2e/import_test.go with TestImportStarter, TestImportDeclined, TestImportRefusals and TestImportInSandbox, plus an `importRun` helper with stdin.

## Changes
- e2e/import_test.go (new)

## Tests run
- gofmt, go vet (plain, integration, e2e): clean
- go test ./...: pass
- go test -tags integration ./internal/...: pass
- go test -tags e2e ./e2e: pass (TestImport* ran, none skipped)

## Changelog note
none

## Deviations from the plan
None. The http case checks the message "--import takes a local file or an https:// URL".

## Follow-ups
None.
