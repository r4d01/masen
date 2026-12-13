# 064-hostrun-init-edit: --init and the new --edit

Status: implemented

## Summary
`--init` (no cloning) and the new `--edit` now share every step from the editing copy on in `internal/hostrun/session.go`. `--edit` without a profile exits 125 (`no profile for <folder>; run masen --init`) and creates nothing. `--init` needs a terminal, asks the overwrite question for an existing profile, offers the starter menu, and asks `save it unchanged?` for starters. A save without `profileId` prints `profileId is missing: add profileId: "<folder>"`.

## Changes
- internal/hostrun/session.go (new): moved helpers, `origin`, `session` (startSignals, abort, pending, askLine, yes, edit), `defaultEditEnv`.
- internal/hostrun/edit.go, init.go: reduced to the two entry points; a comment marks where 065 inserts cloning.
- Tests: init_test.go, init_integration_test.go (new), edit_integration_test.go, hostrun_test.go (`TestStubs` removed), e2e/edit_test.go, e2e/starters_test.go.

## Tests run
- `gofmt -l .`, `go vet ./...` (also with tags integration and e2e): clean.
- `go test ./...`: pass.
- `go test -tags integration ./...`: pass; `-count=20 ./internal/hostrun`: pass.
- `go test -tags e2e ./e2e`: pass.
- Race scope not run locally (CI only on amd64).

## Changelog note
`masen --edit` no longer creates profiles: without one it tells you to run `masen --init`. `masen --init` creates a profile from the starter menu, asking before it overwrites one. Breaking: `--edit` on a folder with no profile now fails.

## Deviations from the plan
- Editor-mechanics integration tests that used `--edit` on a new profile now run through `--init` (new `newInitFixture`, a `initMode` switch in the shared fixture) and stay in edit_integration_test.go; only the starter/menu/creating cases moved to init_integration_test.go. Existing-profile variants stay on `--edit`.
- `TestEditTemplateWithoutBothTerminals`, `TestEditExistingNeverCallsMenu` and `TestEditUnchangedCreatesNothing` were replaced by `TestInitNeedsTerminal`, `TestEditWithoutProfile` and `TestEditUnchangedSavesNothing`.
- Refused-folder checks for `--init` and `--edit` were already covered through `main` in hostrun_test.go (056), so none were added.
- e2e `TestEditFailingEditor` now writes a profile first (needed since `--edit` requires one).

## Follow-ups
- A pseudo-terminal end-to-end test of `--init` overwrite is left to 066.
