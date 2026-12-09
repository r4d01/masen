# 031-spec-check: spec.Check

Status: implemented

## Summary
Added `spec.Check`, the profile checks that need neither the current folder nor host files, for `masen --edit` to run on save. The env-name rule now lives once in `checkEnvKeys`, called by both `buildEnv` and `Check`.

## Changes
- internal/spec/check.go (new), check_test.go (new)
- internal/spec/env.go (`checkEnvKeys`), env_test.go

## Tests run
- Lint: `test -z "$(gofmt -l .)" && go vet ./... && go vet -tags integration ./... && go vet -tags e2e ./...`: clean.
- Unit: `go test ./...`: all pass.
- Race, integration and e2e not run (pure logic change; Race runs in CI).

## Changelog note
none

## Deviations from the plan
None. `Check` labels both entries in the duplicate message "(profile)", since it has no CLI entries.

## Follow-ups
`Build` could adopt shared helpers for the mount error messages later (build.go was not touched, as the plan requires).
