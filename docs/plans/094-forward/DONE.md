# 094-forward: host side of exposed ports

Status: implemented

## Summary
New package `internal/forward`: `Listen` opens the exposed ports, `Serve` hands each inbound connection (one end of a socketpair) to a send function under a shared cap of `MaxOpen` = 256, `Close` ends everything and waits, `Dropped` counts the connections over the cap.

## Changes
- internal/forward/forward.go, forward_test.go, forward_integration_test.go (new)
- internal/sandboxinit/controlfd_test.go: `TestRelayPortAgreesWithSpec`

## Tests run
- gofmt, go vet (plain, integration, e2e): clean
- go test ./...: pass
- go test -tags integration ./internal/... : pass (forward run with -count=3)

## Changelog note
none (not wired into masen until 096)

## Deviations from the plan
None.

## Follow-ups
None.
