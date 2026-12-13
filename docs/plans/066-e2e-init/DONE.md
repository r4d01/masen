# 066-e2e-init: End-to-end cases for --init

Status: implemented

## Summary
End-to-end tests for `--init` on a pseudo-terminal and inside the sandbox: clone, declined overwrite, no terminal, in-sandbox init, and the missing session folder dry run.

## Changes
- e2e/init_test.go (new): TestInitClone, TestInitOverwriteDeclined, TestInitNoTerminal, TestInitInSandbox.
- e2e/starters_test.go: `startInit` now calls the new `startIn`; TestStartClaude first checks the dry run exits 125 naming the session folder with `mkdir -p`.

## Tests run
- Lint command: clean.
- `go test -tags e2e -count=1 ./e2e -v`: all pass; the new and changed tests also with `-count=5`: pass.
- `go test ./...`: pass (no non-test change).

## Changelog note
none

## Deviations from the plan
None. The Esc case is covered by the existing TestStartEsc. Integration tests were not run separately (no non-test change).

## Follow-ups
None.
