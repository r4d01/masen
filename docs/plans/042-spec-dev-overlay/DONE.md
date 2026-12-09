# 042-spec-dev-overlay: dev mode, DevNodes and the overlay type rule

Status: implemented

## Summary
Added the `dev` mount mode to `spec`, profile validation and `--mount`; the exported `spec.DevNodes` list and its refusal as destinations (in `Build` and `Check`); the device rules and the `overlay` type rule in `Build`, run from the `Lstat` of the resolved source (nothing is opened). `Mount` gets `Device` and `Block`.

## Changes
- internal/spec: types.go, paths.go, build.go, check.go (doc comment), devnodes.go (new: `DevNode`, `DevNodes`, `checkType`, `typeName`), tests build_test.go, check_test.go, devnodes_test.go (new).
- internal/profile/profile.go and profile_test.go; internal/hostrun/flags.go and flags_test.go.
- e2e/filesystem_test.go: the `/dev/null` case now expects the refusal (renamed `dev-null-refused`).

## Tests run
- Lint scope: clean.
- `go test ./...`, `go test -tags integration ./...`, `go test -tags e2e -count=1 ./e2e/...`: all pass. The block device test ran against /dev/loop0 on this machine (not skipped).

## Changelog note
New mount mode `dev` for device nodes (`/dev/ttyACM0: dev`), accepted in profiles and `--mount`, but not yet usable: until the bwrap feature (044) lands, a `dev` entry stops with "unknown mode" (exit 125). Mounting the sandbox's own /dev nodes (`/dev/null`, `/dev/pts` ...) is now refused. `overlay` on a FIFO or socket is refused instead of hanging. Device nodes mounted with `ro`, `rw`, `hide` or `overlay` are refused with a hint to use `dev`.

## Deviations from the plan
- The "dev under an rw parent gets self-binds above, none for the node" case is a direct unit test of `selfBinds` with a synthetic device mount, because the fixture can't create device nodes and a device symlink inside an rw folder is refused by the symlink check.
- The folder fix message reads `add one entry per device, e.g. "<path>/NAME: dev"` rather than the architecture's concrete `/dev/bus/usb/001/004` example.

## Follow-ups
- README's quoted mode error is outdated until 048 (as the plan notes).
