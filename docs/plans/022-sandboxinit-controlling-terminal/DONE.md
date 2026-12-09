# 022: sandboxinit controlling terminal

Status: implemented

## Summary
`masen` with a pseudo-terminal now works under real bubblewrap. `__init` starts a session of its own (`setsid`) before `TIOCSCTTY`, so the pseudo-terminal becomes that session's controlling terminal and the program runs as its foreground group.

## Cause (reproduced with bubblewrap 0.12.0)
`TestTrueUnderPTY` failed with `masen: init: controlling terminal: operation not permitted` (exit 125). Evidence, from a program run under `bwrap --unshare-all --die-with-parent --new-session ...` with a pty on 0/1/2: the process had pid 3, pgid 1, sid 1, and `ioctl(TIOCSCTTY)` returned `EPERM`. After `setsid()` (which succeeds, since it isn't a group leader) `TIOCSCTTY` succeeded. So the hypothesis was right: bubblewrap calls `setsid()` in its own process, then forks; `__init` is a child inside that session and not its leader. 010's fallback (accept when `TIOCGPGRP` works) doesn't hold either, because the session has no controlling terminal.

## Changes
- `internal/sandboxinit/sandboxinit.go`: `takeTerminal` calls the new `becomeLeader` (setsid unless already leader), then `TIOCSCTTY`. Both errors are setup failures (exit 125, no `started`). 010's exception (accept a failed `TIOCSCTTY` when `TIOCGPGRP` works) is removed: after `becomeLeader`, `TIOCSCTTY` on the terminal that is already this session's controlling terminal succeeds, so the exception is dead code, and keeping it would hide real failures.
- `internal/sandboxinit/integration_test.go`: `openPTY` helper; `TestControllingTerminal` (existing scenario, now also checks `/dev/tty`); new `TestControllingTerminalNotSessionLeader` (init started as a non-leader in a session without a controlling terminal, as bubblewrap does), `TestControllingTerminalStdoutOnly`, `TestControllingTerminalTaken` (terminal already controls another session: exit 125, no `started`). The first and second fail on the old code. No bubblewrap needed. `becomeLeader` has no separate unit test (calling `setsid` in the test process isn't safe); the integration tests cover it.
- No change to `go.mod`, `go.sum`, `e2e/`, `internal/hostrun/`, `internal/bwrap/`. `--new-session` is unchanged.

## Session and process-group layout under bubblewrap (for 016)
Measured with `ps` inside the sandbox, with a pty on 0/1/2:

| process | pid | pgid | sid | notes |
|---|---|---|---|---|
| bwrap (sandbox pid 1) | 1 | 1 | 1 | leads the session bwrap created with `--new-session`; no controlling terminal |
| `masen __init` | 2 | 2 | 2 | after `setsid`: leads its own session, which has the pty slave as controlling terminal |
| program | 9 | 9 | 2 | own group, the terminal's foreground group (tpgid 9) |

The host terminal is never the controlling terminal of any sandbox process (bubblewrap's session has none; masen only hands over the pty slave), so `TIOCSTI` containment holds: the program's controlling terminal is masen's pseudo-terminal.

## Tests run
- `gofmt -l .` clean, `go vet ./...` and with `-tags integration`: clean.
- `go test -count=1 ./...`: pass.
- `go test -tags integration -count=20 ./...`: pass.
- `go test -tags e2e -count=1 ./e2e/`: pass (including `TestTrueUnderPTY`).
- Cross-build arm64 (amd64 same code): ok. `govulncheck`: only the accepted module-only finding.
- No separate linter beyond vet/gofmt was run (none is configured in CI as far as I saw).

## Changelog note
Running a program in a terminal no longer fails with "controlling terminal: operation not permitted".

## Deviations from the plan
`docs/ARCHITECTURE.md` (*`internal/sandboxinit`*) says "bubblewrap's `--new-session` already gave it a new session". That is wrong for `__init`: bubblewrap's own process leads the new session, `__init` doesn't, so `__init` must call `setsid` itself. For the Architect, via the Planner.

## Follow-ups
- The user checks that the CI `e2e` job is green on the first push after the merge (it can't be seen before).
