# 008-bwrap: bubblewrap arguments and checks

Status: implemented

## Summary
`internal/bwrap` turns a `spec.Spec` into the `bwrap` argument list and data descriptors, prints it shell-quoted for `--dry-run`, and checks the bubblewrap version, setuid bit and kernel for `overlay`.

## Changes
New package `internal/bwrap/`: `bwrap.go` (`Args`, `ControlFD`), `data.go` (empty pipe, generated `ssh_config` pipe), `shell.go` (`Shell`), `check.go` (`Lookup`, `NeedsOverlay`, `CheckVersion`, parsers), and tests.

## Tests run
- Lint command from the architecture: clean.
- `go test -count=1 ./...`: all pass (bwrap also with `-count=3`).

## Changelog note
none (internal building block).

## Deviations from the plan
- `Shell` finds data descriptors by walking bubblewrap options by arity, not by matching `--bind-data` anywhere, so a program argument or environment value equal to `--bind-data` is not rewritten.
- The generated `ssh_config` goroutine and host file are released when the reader closes early.

## Follow-ups
- 013 passes `ExtraFiles = [control, files...]` and must close the returned files after `bwrap` starts.
- `CheckVersion` runs `bwrap --version` (a subprocess) and reads `/proc/sys/kernel/osrelease`; only the pure `verify` and parsers are unit-tested.
