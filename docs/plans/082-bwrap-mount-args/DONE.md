# 082-bwrap-mount-args: One builder for the mount arguments

Status: implemented

## Summary
`Args` creates a `builder` (home, argv, files, remount) and calls `mount(m)` per mount. No function returns more than two values. `bindRW` and `tmpOverlay` write the rw bind and directory overlay lists once for both the self-bind and default branches. `data(flag, open, dest)` opens a data file, keeps it and names its descriptor, with one error check, for the generated ssh_config, the overlay file and the hidden file.

## Changes
internal/bwrap/bwrap.go. No test changes; the golden tests pass unchanged.

## Tests run
- gofmt, go vet (plain, integration, e2e tags): clean
- go test ./...: pass
- go test -tags integration ./internal/...: pass
- go test -tags e2e ./e2e: pass
- govulncheck (go1.27.5): no called vulnerabilities
- Race: CI only

## Changelog note
none

## Deviations from the plan
None.

## Follow-ups
none
