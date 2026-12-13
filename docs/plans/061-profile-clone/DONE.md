# 061-profile-clone: Profile cloning

Status: implemented

## Summary
Added `profile.Candidates` and `profile.CloneText` with the `Candidate` type, as specified under *Cloning*.

## Changes
- internal/profile/clone.go (new)
- internal/profile/clone_test.go (new)

## Tests run
- `gofmt -l internal`, `go vet ./...`: clean.
- `go test ./internal/profile -count=1`: pass (FIFO case runs under a 5-second limit).

## Changelog note
none (internal; `--init` cloning is wired in 065)

## Deviations from the plan
None. A CRLF source keeps `\r` on the rewritten profileId line.

## Follow-ups
065 must run `spec.Check` on each candidate and sort the list.
