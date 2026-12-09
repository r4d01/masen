# 030-profile-safe-open: memory

## Current step
All plan steps 1-6 implemented; awaiting user confirmation.

## Done so far
- load.go: readChecked (Lstat, O_NONBLOCK open, fstat match, checkFile on fstat, clear O_NONBLOCK, 1 MiB read), Load uses it.
- Unit tests: FIFO/socket/folder with 5 s limit, readChecked result; TestFileChecks updated for checkFile(*Stat_t).
- e2e TestRefFIFOProfile (named and default).

## Next steps
Write DONE.md (Status: implemented), delete this file, commit after user confirms.

## Decisions made
- errSymlink/errNotRegular/errChanged helpers share refusal wording.

## Open questions
none

## Test status
go test ./..., go test -race ./internal/profile, go test -tags e2e ./e2e/... pass. golangci-lint not installed locally (go vet clean).
