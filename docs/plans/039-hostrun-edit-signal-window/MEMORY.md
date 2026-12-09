# 039-hostrun-edit-signal-window: memory

## Current step
Implemented and tested; waiting for the user's confirmation before DONE.md.

## Done so far
- Tests added first (TestEditSignalsCaughtUntilFolderRemoved, ...OnSigterm); against f000ce9's edit.go, saved, no changes, editor fails and SIGTERM failed (folder present at stopNotify), conflict passed.
- Fix: cleanup defer moved after the stopNotify defer in edit.go.
- Lint, Unit, Integration -count=20 pass.

## Next steps
After confirmation: DONE.md (note the fail check and the panic-path remark), delete MEMORY.md, commit, `git show --stat HEAD`.

## Decisions made
The fixture's stopNotify (run and simple) now records calls and masen-edit-* entries; existing tests unchanged.

## Open questions
None.

## Test status
Lint OK; go test ./... OK; go test -tags integration -count=20 ./... OK. Race not run (CI only).
