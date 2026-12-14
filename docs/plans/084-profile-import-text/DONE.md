# 084-profile-import-text: ImportText

Status: implemented

## Summary
`profile.ImportText` returns `# masen profile for <folder>` plus the template with `${masen.WorkingDirectory}` and `${masen.ClaudeCodeEscapedWorkingDirectoryPath}` expanded, with the errors and refusals from the plan. Nothing calls it yet.

## Changes
- internal/profile/import.go (new)
- internal/profile/import_test.go (new)

## Tests run
- gofmt, `go vet ./...` with no tags, `integration` and `e2e`: clean.
- `go test ./...`: pass.
- `go test -tags integration ./internal/...`: pass.

## Changelog note
none

## Deviations from the plan
The unexported `expand` takes a value function so a test can feed it a value containing `${masen.` text (no folder can produce one through `ImportText`).

## Follow-ups
Decode cases with `Parse` move to 087, as the plan says.
