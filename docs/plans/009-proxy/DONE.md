# 009-proxy: host-side filtering proxy

Status: implemented

## Summary
`internal/proxy`: an HTTP/1.1 proxy (`New`, `Serve`, `Close`, `Refused`) that checks the allowlist before any resolution, filters resolved addresses with the full table (embedded IPv4 in mapped, NAT64 and 6to4 addresses, Teredo always refused), and dials only the checked IP. `CONNECT` is tunnelled with half-close; plain `http://` goes through `httputil.ReverseProxy` with a forced outgoing `Host`. Refusals get `403` and are recorded (100 distinct plus a count).

## Changes
`internal/proxy/`: `types.go`, `filter.go`, `handler.go`, `refusals.go`, `server.go`, and tests (`filter_test.go`, `handler_test.go`, `integration_test.go`).

## Tests run
- Lint (gofmt, vet incl. integration and e2e tags): clean.
- `go test ./...`: pass.
- `go test -tags integration -count=100 ./internal/proxy`: pass. Full `-tags integration ./...`: pass.
- Race: not run locally (arm64); CI only.

## Changelog note
none (internal component, not yet wired into the CLI).

## Deviations from the plan
- `Refused()` returns `(list []Refusal, others int)` as in plan step 1.
- Resolver failure and dial failure answer `502` and are not recorded as refusals.
- Any method is allowed on absolute `http://` requests (only origin-form, `https://` and other schemes are refused); `CONNECT` needs `host:port`.
- Go's server itself answers `400` to malformed request targets before the handler runs, so those are not recorded.
- `Close()` also closes open `CONNECT` tunnels (hijacked connections are otherwise not tracked by `http.Server`).

## Follow-ups
- 013 should call `Close()` after the program exits and read `Refused()` for 007's list; `Serve` returns `http.ErrServerClosed` after `Close`.
