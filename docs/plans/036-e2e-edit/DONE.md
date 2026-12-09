# 036-e2e-edit: End-to-end tests for `--edit`

Status: implemented

## Summary
End-to-end tests for `masen --edit` with the built binary: four host cases (new default profile, named profile from the home folder, usage errors, failing editor) and two in-sandbox cases (profile folder mounted `ro`, no mount). The inner folder checks accepted the sandbox's tmpfs home, so the stop rule did not trigger.

## Changes
- e2e/edit_test.go (new): runner `editRun`, helpers `editScript`, `editEmpty`, `editPerm`, `editInSandbox`, `editHostUnchanged`, and the tests. All identifiers start with `edit`. No harness file changed.

## Tests run
- Lint: `gofmt -l .`, `go vet ./...`, `go vet -tags integration ./...`, `go vet -tags e2e ./...`: clean.
- `go test -tags e2e -count=2 ./e2e/...`: ok.
- Broken expectations (modes, status number, inner code, argument count) made TestEditNewDefaultProfile, TestEditFailingEditor and TestEditInSandboxNoMount fail; reverted.

## Changelog note
none

## Deviations from the plan
none

## Follow-ups
- TestEditNamedProfileFromHome and TestEditInSandboxReadOnlyProfileFolder were not checked for sensitivity (the mutation run did not make them fail). Consider a check that they fail against a wrong expectation.
