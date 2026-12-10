# 052-profile-starter-commented-alternatives: commented alternatives in the starter merge

Status: implemented

## Summary
In the starter merge, only active entries count as listed. A commented alternative no longer hides a later starter's active entry with the same name; a repeated commented alternative becomes the `(listed under <starter>)` line naming the starter that first showed it.

## Changes
- internal/profile/starter.go: `section` keeps an `active` set and a `shown` set.
- internal/profile/starter_test.go: `TestRenderCommentedAlternatives` (test-only starter lists).

## Tests run
- `gofmt -l .`, `go vet ./...`: clean (no golangci-lint installed here).
- `go test ./...`: all packages pass, existing starter and README tests unchanged.
- Byte equality: the text of every non-empty subset of the real starters, built on `main` and on the branch with a temporary dump test (removed), is identical (4095 bytes).

## Changelog note
none

## Deviations from the plan
None. Golden check done by hand once, as the plan allowed.

## Follow-ups
none
