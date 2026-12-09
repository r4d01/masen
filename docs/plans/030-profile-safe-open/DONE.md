# 030-profile-safe-open: Profile safe open

Status: implemented

## Summary
A profile is now `Lstat`ed before it is opened, so a FIFO, socket, device or folder at the profile path is refused without being opened and masen never hangs. The checks live in one internal function, `readChecked`, which `ReadForEdit` and `Save` (033) must reuse.

## Changes
- internal/profile/load.go: `readChecked`, `checked` struct, refusal helpers; `checkFile` takes a `*unix.Stat_t`; `Load` uses `readChecked`.
- internal/profile/profile_test.go: `TestSpecialFilesNotOpened`, `TestReadCheckedResult`; `TestFileChecks` updated for the new `checkFile` signature.
- e2e/refusals_test.go: `TestRefFIFOProfile`.

## Tests run
- `go test ./...`: pass.
- `go vet -tags e2e ./...`: clean; gofmt clean.
- `go test -tags e2e -count=1 -run TestRef ./e2e/`: pass (the other e2e tests were not run).
- Race and Lint not run locally: the race runtime aborts on this machine ("FATAL: Found 39 - Supported 48") and golangci-lint is not installed. Left to CI, as the user decided.

## Changelog note
A FIFO, socket, device or folder at the profile path is now refused ("the profile is not a regular file") instead of hanging masen.

## Deviations from the plan
None.

## Follow-ups
033 must call `readChecked` instead of opening profiles itself.
