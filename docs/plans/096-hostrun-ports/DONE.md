# 096-hostrun-ports: exposed ports in hostrun

Status: implemented

## Summary
`--port` and the profile's `ports` work end to end: `hostrun` passes them to `spec.Build`, opens them with `forward.Listen` before the summary, serves connections to `__init` through the control listener, closes the forwarder on every exit path, and shows the dropped count in the refusals. The README documents exposed ports. 094's `TestIPv6Fallback` is fixed.

## Changes
- internal/forward/forward_integration_test.go: `server` and `freePort` build the address with `net.JoinHostPort`; skip only on `EADDRNOTAVAIL`, any other listen error fails.
- internal/hostrun/flags.go: `portFlag`, `options.ports`, usage text; `--port` counts as another option for `--edit`/`--import`.
- internal/hostrun/hostrun.go: ports into `spec.Input`; `forward.Listen` after all checks and before the summary (data files closed on error).
- internal/hostrun/run.go: `runConfig.Forward` (nil allowed); `Serve` after start; closed by a `defer` (Close is safe twice) and before the refusals; `toSummary` gets `Dropped`.
- Tests: flags_test.go, hostrun_test.go, run_test.go, run_integration_test.go.
- README.md: usage, options, summary example, new *Exposed ports* section with every message, threat model, limitations, refused requests.

## Tests run
- Lint: pass.
- Unit `go test -count=1 ./...`: pass.
- Integration `go test -count=1 -tags integration ./internal/...`: pass.
- End-to-end `go test -count=1 -tags e2e ./e2e`: pass.
- Vulnerabilities (go1.27.5): exit 0, one module finding not called.
- `go test -count=1 -tags integration -run IPv6 -v ./internal/forward`: `TestIPv6Fallback` PASSED (ran, not skipped; this host has IPv6 loopback).

## Changelog note
New `--port [ADDRESS:][HOSTPORT:]PORT` option and `ports:` profile key expose a TCP port the sandboxed program listens on, for example `masen --port 3000 npm run dev`.

## Deviations from the plan
None. The README error list uses concrete examples, checked against the built binary.

## Follow-ups
- The README summary example still ends with a `bwrap ...` line left over from the removed `--dry-run`.
