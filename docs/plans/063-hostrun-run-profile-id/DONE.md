# 063-hostrun-run-profile-id: pass profileId to the summary

Status: implemented

## Summary
`hostrun` fills `summary.Info.ProfileID` from the loaded profile. Runs without a profile and with a profile without `profileId` are covered by integration tests, and both cases end to end.

## Changes
- internal/hostrun/hostrun.go: `ProfileID: res.Profile.ID`.
- internal/hostrun/hostrun_test.go: `TestSummaryProfileID`.
- internal/hostrun/run_integration_test.go: `TestNoProfileRunsWithDefaults`, `TestProfileWithoutIDNeverStartsBwrap` (through `main`, with a marker set in the injected `run`).
- e2e/noprofile_test.go (new): `TestNoProfile`, `TestProfileIDInSummary`.

## Tests run
- `go vet` (default and integration,e2e tags): clean. `golangci-lint` is not installed here, so Lint was not run.
- `go test -count=1 ./...`: pass.
- `go test -tags integration -count=1 ./internal/hostrun`: pass.
- `go test -tags e2e -count=1 ./e2e`: pass.

## Changelog note
The run summary shows the profile's `profileId` after its path.

## Deviations from the plan
The integration "fake bwrap never runs" check uses a marker set when the injected `run` is reached, since the fake is the test binary itself.

## Follow-ups
Run `golangci-lint` (not available in this environment).
