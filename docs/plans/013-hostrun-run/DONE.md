# 013-hostrun-run: hostrun Run wired to the real sandbox

Status: implemented

## Summary
`hostrun.Run` now starts the sandbox for real: it builds the bwrap command, serves the control channel and proxy, relays the run, and maps the result to an exit code and summary. Fake-bwrap integration tests, a relay integration test, a controlFD agreement test, an e2e harness with smoke tests and a CI e2e job were added. All e2e smoke tests pass except `TestTrueUnderPTY`, which exposes a bug in `internal/sandboxinit` (see Follow-ups). The user accepted the feature as implemented with this recorded.

## Changes
- `internal/hostrun/run.go` (runWith, runEnv, toSummary, exitCode), `run_test.go`, `run_integration_test.go` (fake bwrap), `hostrun_test.go` (TestRealRunStub removed)
- `internal/connect/relay_integration_test.go`
- `internal/sandboxinit/controlfd_test.go` (test only)
- `internal/bwrap/bwrap.go` (comment only)
- `e2e/harness_test.go`, `e2e/smoke_test.go`
- `.github/workflows/ci.yml` (e2e job)

## Tests run
| Scope | Result |
|---|---|
| Lint | pass |
| Unit | pass |
| Integration (-count=20) | pass |
| Cross-build | pass |
| govulncheck | pass |
| E2E | all pass except TestTrueUnderPTY |

`-race` was never run locally, only in CI. No overlay smoke tests were run.

## Changelog note
`masen` now runs commands inside the sandbox and returns their exit code, with a summary of refused requests. Known issue: running `masen` with a pseudo-terminal currently fails with exit 125 (see Follow-ups).

## Deviations from the plan
Decisions made during implementation:
- The control listener's refused count is its own summary list entry, only when non-zero, with method "-" and host "control channel". `others` stays the proxy's number.
- `Serve` returning `net.ErrClosed` is treated as normal, besides `http.ErrServerClosed` (the channel can end before `p.Close`).
- The forced setup-failure e2e test uses a bwrap wrapper script placed first on PATH.
- The fake bwrap reads only the requested number of data fds.

## Follow-ups
- Planner: `TestTrueUnderPTY` fails. `masen true` on a pseudo-terminal exits 125 with `masen: init: controlling terminal: operation not permitted`. Suspected cause (unverified): `__init` is not a session leader under `bwrap --new-session`, so TIOCSCTTY is refused; it probably needs a `setsid` first. The fix belongs in `internal/sandboxinit` non-test code and needs its own plan item. The e2e CI job will fail until it lands.
- The architecture wording on the controlFD test is already fixed in b59a1cd.
- 021 still bumps actions.
