# 058-summary-profile-id: Summary shows the profileId

Status: implemented

## Summary
`summary.Info` has a `ProfileID` field. With a profile the line is `Profile: <path> (profileId <id>)`; without one it is `Profile: none for this folder, using the defaults; masen --init (or masen --create) creates <path>`. Path and ID are escaped.

## Changes
internal/summary/summary.go, internal/summary/summary_test.go

## Tests run
`gofmt -l`, `go vet ./internal/summary`, `go test -count=1 ./internal/summary ./internal/hostrun`: pass. Full Lint/Unit scope not run beyond these.

## Changelog note
The startup summary shows the profile's profileId, and without a profile says the defaults are used and how to create one.

## Deviations from the plan
None. The plan did not fix the layout of the ID, so it is ` (profileId <id>)` after the path.

## Follow-ups
`hostrun` does not yet set `ProfileID` (056 owns that).
