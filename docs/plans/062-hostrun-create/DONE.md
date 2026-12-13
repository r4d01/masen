# 062-hostrun-create: masen --create

Status: implemented

## Summary
`masen --create` writes `profile.Template(cwd)` through `profile.Save` and prints only the path on stdout. An existing profile (valid, without `profileId`, or invalid) and a `*profile.Conflict` give `masen: <path> already exists; edit it with masen --edit, or overwrite it with masen --init` (exit 125). Other errors print `masen: <escaped error>`, exit 125.

## Changes
- internal/hostrun/create.go (real body; `createEnv` injects ReadForEdit and Save for unit tests)
- internal/hostrun/create_test.go, create_integration_test.go (new)
- e2e/create_test.go (new)
- internal/hostrun/hostrun_test.go: removed the `--create` stub check from TestStubs

## Tests run
- Lint (gofmt, vet with and without tags integration, e2e): clean
- `go test ./...`: pass
- `go test -tags integration ./internal/hostrun/`: pass
- `go test -tags e2e ./e2e`: pass
- Not run: Race, Vulnerabilities.

## Changelog note
`masen --create` now works: it creates the current folder's profile from the empty template and prints its path. Refuses an existing profile.

## Deviations from the plan
- hostrun_test.go is outside *Touches*, but its TestStubs asserted the `--create` stub message and had to lose that check.
- The e2e sandbox case creates the profile in a subfolder of the sandbox's in-memory home and checks the host profile folder is unchanged.

## Follow-ups
None.
