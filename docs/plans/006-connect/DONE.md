# 006-connect: SSH connect helper

Status: implemented

## Summary
`internal/connect` now implements `__connect HOST PORT`: it dials the relay at `127.0.0.1:3128`, sends `CONNECT host:port`, requires a 200 and copies stdin/stdout through the tunnel (half-closing on stdin EOF). Refusals print `masen: <status>: <escaped reason>` and exit 1; wrong arguments exit 125 with a usage line.

## Changes
- internal/connect/connect.go (standard library only)
- internal/connect/connect_test.go (unit)
- internal/connect/connect_integration_test.go (integration, loopback fake CONNECT server)

## Tests run
- Lint command from ARCHITECTURE.md: clean.
- `go test -count=3 ./...`: pass.
- `go test -tags integration -count=5 ./internal/connect/`: pass (echo tunnel with data in the same write as the 200, 403 refusal with escaped reason).
- Not run: Vulnerabilities, e2e and cross-build (no e2e exists yet for this feature; `-race` was not run).

## Changelog note
none (internal helper; user-visible with the ssh integration in later features).

## Deviations from the plan
- A 30 s deadline covers the handshake only; a 10 s dial timeout was added.

## Follow-ups
- The test against the real proxy comes in 013-hostrun-run.
