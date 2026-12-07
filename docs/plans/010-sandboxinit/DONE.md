# 010-sandboxinit: Sandbox init

Status: implemented

## Summary
`__init` in `internal/sandboxinit`: closes inheritance of the control fd (fd 3) and every descriptor above it, disables dumping, takes the controlling terminal when one of 0 to 2 is a terminal, runs the relay on `127.0.0.1:3128`, sends `started`, looks up and starts the program in its own (foreground) process group, forwards host signals to the group, kills the group when the channel closes, and maps exit codes (125, 126, 127, 128+N).

## Changes
internal/sandboxinit/{sandboxinit.go, relay.go, sandboxinit_test.go, integration_test.go}. Imports only the standard library, `internal/control` and `golang.org/x/sys/unix`.

## Tests run
- Lint (gofmt, vet with no tag, `integration`, `e2e`): clean.
- Unit `go test ./...`: pass.
- Integration `go test -tags integration -count=30 ./internal/sandboxinit/`: pass. Covers started before the program and before the lookup, no `started` after a setup failure (125), exit codes 0, 1, 42, 127, 126 (not executable, bad format, directory), 137, 143, signal forwarding to the whole process group, program killed when the channel closes, descriptors 3, 4 and 5 not inherited, a relayed connection with half-close, and a pseudo-terminal (program sees a terminal and is the foreground group).
- Not run: `-race` (CI only, see PLAN decisions).

## Changelog note
none

## Deviations from the plan
- `TIOCSCTTY` failure is tolerated when the descriptor already is the controlling terminal of the session (checked with `TIOCGPGRP`), because `TIOCSCTTY` fails with EPERM when `__init` isn't a session leader. If it is neither, `__init` exits 125.

## Follow-ups
- 008/013: bubblewrap's `__init` may not be a session leader; if the terminal isn't already its controlling terminal, `TIOCSCTTY` fails and init exits 125. Check in the 013/016 end-to-end runs.
- 013 must test that `controlFD` here equals `bwrap.ControlFD`, and that `Relay` works against the proxy.
- `__init` doesn't reap orphans or kill leftover group members after the program exits.
