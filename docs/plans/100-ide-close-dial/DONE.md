# 100-ide-close-dial: Link.Close cancels dials

Status: implemented

## Summary
`ide.Link` has a context that `Close` cancels first; every dial uses `DialContext` with it (10 s timeout kept). Added the missing lock-folder `spec` cases; all passed on the existing code.

## Changes
- internal/ide/link.go: context, cancel in `Close`, `dial` field (default `dialTCP`).
- internal/ide/export_integration_test.go (new, integration tag): `SetDial` test hook.
- internal/ide/link_integration_test.go: `TestLinkCloseCancelsDial`.
- internal/spec/ide_test.go: `TestIDEWritableLockFolder`.

## Tests run
gofmt, go vet (plain, integration, e2e): clean. `go test ./...`, `go test -count=1 -tags integration ./internal/...`, `go test -count=1 -tags e2e ./e2e`: all ok. govulncheck (go1.27.5): no called vulnerabilities. go.mod/go.sum unchanged; README needs no change.

## Changelog note
none

## Deviations from the plan
- The test hook lives in a new file, internal/ide/export_integration_test.go, not listed in Touches (test-only, needed because the integration tests are in package ide_test).
- No spec case failed, so internal/spec/ide.go is unchanged.

## Follow-ups
The architecture's "Planned as a follow-up feature" note under `internal/ide` can be removed.
