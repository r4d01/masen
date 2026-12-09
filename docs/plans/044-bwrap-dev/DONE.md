# 044-bwrap-dev: bwrap emits dev mounts

Status: implemented

## Summary
`bwrap.Args` now emits `--dev-bind SRC DEST` for mounts with mode `dev`, in path order with the other mounts and without a `--remount-ro`. A self-bind with mode `dev` still returns the existing error.

## Changes
- internal/bwrap/bwrap.go: `case spec.ModeDev` in the default branch.
- internal/bwrap/args_test.go: `TestDevBind`, `TestDevBelowFolderLeavesFolderUnchanged` (hide and ro), `TestSelfBindDevIsAnError`.

## Tests run
- `go vet ./internal/bwrap`, `gofmt -l internal`: clean.
- `go test ./...`: all packages pass.
- golangci-lint is not installed in this environment, so the Lint scope was only approximated with vet and gofmt; CI should run it.

## Changelog note
Entries with mode `dev` now work in a sandbox: the device is bound into it. (If released together with 042, the "unknown mode" interim note from 042 should be dropped.)

## Deviations from the plan
The optional internal-error check for a `dev` mount without `Device` was not added (`spec` guarantees it).

## Follow-ups
None.
