# 035-hostrun-edit: masen --edit in hostrun

Status: implemented

## Summary
`masen --edit [--profile NAME]` opens the profile in `$VISUAL`, `$EDITOR` or `vi` on an editing copy, checks the result with `profile.Parse` and `spec.Check`, offers to reopen on invalid text, and saves with `profile.Save`. Signals stay caught for the whole session, as settled in architecture 4fca7d2.

## Changes
- internal/hostrun/flags.go, flags_test.go: `--edit` flag, usage text, `--edit takes only --profile` error.
- internal/hostrun/hostrun.go, hostrun_test.go: `deps.edit`, dispatch before the run's checks, `specMounts` helper.
- internal/hostrun/edit.go (new), edit_test.go (new), edit_integration_test.go (new).
- README.md: the *Profiles* sentence now says "A run only reads profiles; ...".

## Tests run
- Lint (gofmt, vet with default, integration and e2e tags): ok.
- `go test ./...`: ok.
- `go test -tags integration -count=20 ./...`: ok.
- `go test -tags e2e -count=1 ./e2e/...`: ok.
- `-race` could not run locally (ThreadSanitizer unsupported VMA range on this arm64 host); CI covers it. `govulncheck` not run.

## Changelog note
New: `masen --edit` (optionally with `--profile NAME`) creates or edits a profile in your editor, checks it, and saves it atomically.

## Deviations from the plan
None.

## Follow-ups
- README.md line 243 (sandbox section) says "masen never creates files or folders on the host", which `--edit` makes untrue. It is outside 035's Touches; 037 (README `--edit`) should fix it.
