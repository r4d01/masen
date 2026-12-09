# 033-profile-edit-support: profile edit support

Status: implemented

## Summary
The `profile` side of `--edit`: `Parse`, `ReadForEdit`, `Template` and `Save` with `*Conflict`, all built on 030's checked read.

## Changes
- internal/profile/load.go: `Parse` (used by `Load`), `checked.mode`, shared over-size text.
- internal/profile/refusal.go: `Conflict`.
- internal/profile/edit.go (new): `Original`, `ReadForEdit`, `Save`.
- internal/profile/template.go (new): `Template`.
- internal/profile/edit_test.go, template_test.go (new).

## Tests run
- Lint (gofmt, go vet plain, integration, e2e tags): clean.
- `go test ./...`: pass.
- `go test ./internal/profile -count=20`: pass.
- `-race` not runnable on this machine (ThreadSanitizer VMA); left to CI.

## Changelog note
none (internal support for the later `--edit` option).

## Deviations from the plan
None.

## Follow-ups
None.
