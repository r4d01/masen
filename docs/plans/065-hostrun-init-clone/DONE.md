# 065-hostrun-init-clone: Cloning in --init

Status: implemented

## Summary
`masen --init` now lists other folders' profiles as clone candidates: runs `spec.Check` on each, prints the left-out note (sorted, escaped), asks `Clone existing? [y/n]` only when a candidate is left, and shows a `Single` menu sorted by profileId (file names added to repeated ids). The pick opens the editor with `profile.CloneText` (origin `fromClone`, so it asks `save it unchanged?`).

## Changes
- internal/hostrun/init.go: clone flow, `cloneAnswer`, `cloneRows`, shared `menuOutcome` for both menus.
- internal/hostrun/init_test.go, init_integration_test.go: unit and integration cases.

## Tests run
- gofmt, go vet (plain, integration, e2e): clean.
- `go test -count=1 ./...`: pass.
- `go test -tags integration -count=1 ./...` and `-count=20 ./internal/hostrun`: pass.
- `go test -tags e2e -count=1 ./...`: pass. Race not run (arm64).

## Changelog note
`masen --init` offers to clone another folder's profile.

## Deviations from the plan
- The read-error test makes the profile folder mode 0100 (not 0): with 0 the earlier own-profile read fails first.

## Follow-ups
None.
