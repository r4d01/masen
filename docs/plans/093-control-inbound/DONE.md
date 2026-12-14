# 093-control-inbound: control channel carries inbound connections

Status: implemented

## Summary
The control channel now carries inbound connections from host to sandbox (`msgInbound`, one descriptor, a port). `Sandbox.Recv` replaces `RecvSignal` and returns a `Message` (signal or `*Inbound`). `__init` serves each inbound message with `ServeInbound`: dial `127.0.0.1:PORT`, fall back to `[::1]:PORT` on ECONNREFUSED, then copy both ways. Nothing sends inbound messages yet.

## Changes
- internal/control: wire.go (`msgInbound`, `Inbound`, `Message`, `encodeInbound`, `decodeInbound`, `decodeSandbox`), host.go (`SendInbound`), sandbox.go (`Recv`), tests.
- internal/sandboxinit: inbound.go (new), relay.go (`join` shared copy code), sandboxinit.go (`relayPort` constant, control loop uses `Recv`), integration tests.
- internal/hostrun/run_integration_test.go: uses `Recv` (outside the listed Touches, a one-line caller update forced by removing `RecvSignal`).

## Tests run
- gofmt, go vet (plain, integration, e2e): clean.
- go test ./...: pass.
- go test -tags integration ./internal/...: pass (IPv6 fallback test ran, not skipped).
- go test -tags e2e ./e2e: pass.
- govulncheck: see run output in session (not a blocker for this change).

## Changelog note
none

## Deviations from the plan
- Touched internal/hostrun/run_integration_test.go because it called `RecvSignal`.

## Follow-ups
- 094 adds the relay-port vs `spec.RelayPort` check in controlfd_test.go.
