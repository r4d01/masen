# 001-project-skeleton: Project skeleton

Status: implemented

## Summary
Go module with the three allowed modules pinned, the `cmd/masen` role dispatch, stub packages for the three roles, and the CI `check` job.

## Changes
go.mod, go.sum, cmd/masen/{main.go,main_test.go}, internal/{hostrun,sandboxinit,connect}/*.go (stubs, exit 125), .github/workflows/ci.yml, .gitignore.

## Tests run
- Lint: clean.
- Vulnerabilities (`govulncheck@latest`): no vulnerabilities found.
- Unit `go test ./...`: pass. Integration `go test -tags integration ./...`: pass (no tests besides unit).
- Cross-build amd64 and arm64: pass.

## Changelog note
none

## Deviations from the plan
None. Pinned versions as planned: yaml v3.0.6, x/term v0.40.0, x/sys v0.41.0. `go doc` confirms `Decoder.KnownFields` exists in v3.0.6. go.mod marks the three requires `// indirect` because no package imports them yet; the first feature importing each will need `go mod tidy` or to drop the comment (cosmetic).

## Follow-ups
The `e2e` CI job is added in 013-hostrun-run.
