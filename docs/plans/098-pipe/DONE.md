# 098-pipe: shared half-close join

Status: implemented

## Summary
`internal/pipe.Join(a, b net.Conn)` now holds the half-close copy rule. The identical `join` functions in `forward` and `sandboxinit` are gone. No behaviour change.

## Changes
- internal/pipe/pipe.go, pipe_test.go (new; standard library only)
- internal/forward/forward.go, internal/sandboxinit/relay.go, internal/sandboxinit/inbound.go use `pipe.Join`; unused `closeWriter` types removed from both.

## Tests run
gofmt, go vet (plain, integration, e2e tags), `go test ./...`, `go test -tags integration ./internal/...`, `go test -tags e2e ./e2e`, govulncheck (go1.27.5): all pass; 0 vulnerabilities in called code. No existing test file edited; go.mod and go.sum unchanged.

## Changelog note
none

## Deviations from the plan
internal/sandboxinit/inbound.go also called `join`, so it was changed to `pipe.Join` (not listed under Touches, same package). The two original `join` functions were identical in behaviour.

## Follow-ups
none
