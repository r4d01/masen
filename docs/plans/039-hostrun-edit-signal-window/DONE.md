# 039-hostrun-edit-signal-window: keep --edit signals caught until cleanup

Status: implemented

## Summary
In `editWith`, the cleanup of the editing folder now runs before `stopNotify`, so SIGINT, SIGTERM, SIGQUIT and SIGHUP stay caught until the folder is removed. This closes the window found in 035's verification.

## Changes
- `internal/hostrun/edit.go`: the cleanup `defer` moved after `defer env.stopNotify(sigs)` (deferred calls run last-in first-out), with a comment. No other change.
- `internal/hostrun/edit_integration_test.go`: the fixture's injected `stopNotify` (in `run` and `simple`) records its calls and the `masen-edit-*` entries in `TMPDIR` at call time. New `TestEditSignalsCaughtUntilFolderRemoved` (saved, no changes, editor `exit 3`, conflict) and `TestEditSignalsCaughtUntilFolderRemovedOnSigterm`. Existing tests unchanged.

## Tests run
- Lint (gofmt, vet, vet with integration and e2e tags): clean.
- `go test ./...`: all packages ok.
- `go test -tags integration -count=20 ./...`: all packages ok.
- Race: not run locally (CI only, arm64).
- Fail check, once, on edit.go as of f000ce9 with the new tests: saved, no changes, editor fails and SIGTERM failed (the `masen-edit-*` folder was still present when `stopNotify` ran); the conflict case passed, as expected (folder kept, `stopNotify` called once). All pass after the fix.

## Changelog note
none (an internal fix to a narrow window; a signal arriving at exactly that moment could leave the temporary editing folder behind).

## Deviations from the plan
None.

## Follow-ups
The panic path is not tested: forcing a panic inside `editWith` would need a test hook in production code. The single defer order covers it, because both defers are in one function and run in the same order on a panic.
