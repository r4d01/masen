# 026-ci-tiocsti-report: CI report of dev.tty.legacy_tiocsti and bubblewrap version

Status: implemented

## Summary
Added one step, `Kernel and bubblewrap`, to the `e2e` job, between `Allow unprivileged user namespaces` and `End-to-end`. It runs `sysctl dev.tty.legacy_tiocsti || true; bwrap --version`. Nothing else changed.

## Changes
- `.github/workflows/ci.yml`

## Tests run
- `gofmt -l .`, `go vet ./...`, `go vet -tags e2e ./...`: clean (Lint scope).
- The workflow itself can only be checked by a CI run after the push.
- Local values for comparison: `dev.tty.legacy_tiocsti = 1`, `bubblewrap 0.12.0`.

## Changelog note
none

## Deviations from the plan
None. The architecture's list of `e2e` steps doesn't mention this step; the Architect may add it.

## Follow-ups
- To be checked by the user: after the merge, the first CI run must show both values in the `Kernel and bubblewrap` step's log. The user brings the values to the Planner, who records them in PLAN.md *Decisions*.
- Architect: mention the diagnostic step in `docs/ARCHITECTURE.md` (Runtime and deployment, GitHub Actions).
