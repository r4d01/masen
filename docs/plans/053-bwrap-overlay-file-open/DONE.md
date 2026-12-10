# 053-bwrap-overlay-file-open: open an overlay file source like a profile

Status: implemented

## Summary
`Args` now opens an `overlay` file source with `O_RDONLY|O_NOFOLLOW|O_NONBLOCK|O_NOCTTY|O_CLOEXEC`, checks with `fstat` that it is a regular file, and clears `O_NONBLOCK` before the descriptor goes to bubblewrap. A FIFO, device or symlink swapped in after `spec`'s `Lstat` fails with `<path>: changed while being checked`, unread and not followed.

## Changes
- internal/bwrap/bwrap.go: new `openOverlayFile`, used in the `ModeOverlay` file branch (standard library only).
- internal/bwrap/args_test.go: tests for FIFO (no writer), symlink to a mode-0000 file, `/dev/null`, all within 5 s with `files` nil, and one that the descriptor is blocking.

## Tests run
- `go test ./...`: pass.
- `go test -tags e2e ./e2e -run Overlay`: pass.
- `go vet ./...`, `gofmt -l .`: clean.
- `go test -race`: not runnable here (ThreadSanitizer: unsupported VMA range on this kernel); left to CI.
- golangci-lint is not installed here.

## Changelog note
A file mounted with `overlay` that is swapped for a FIFO, device or symlink between the check and the start is now refused instead of being read.

## Deviations from the plan
None. A missing source (ENOENT) is also reported as "changed while being checked", as profile loading does.

## Follow-ups
none
