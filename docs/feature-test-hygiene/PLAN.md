# Test hygiene

## Why
Some tests still depend on the developer's machine. `TestRunStubsReturn125` can read the real profile for its folder. `TestPortsReachRun` and `TestEntrypointByName` bind host port 3000. The fake runner never closes `c.Files`. `make test` fails on this arm64 host because it runs `-race`, and `make build` does not use the static release flags. A few comments describe behaviour the code no longer has.

## Design
- `TestRunStubsReturn125` sets `HOME` to a temporary folder (`t.Setenv`) and runs in a temporary project (`t.Chdir`).
- Host ports come from `freeTCPPort` as `HOST:3000`, so the sandbox port stays 3000: the profile port in `TestPortsReachRun` and `--port` in `TestEntrypointByName`.
- The fake `run` callback closes `c.Files`; it takes ownership like the real runner.
- Makefile: `test` runs `go test ./...`; `build` uses `CGO_ENABLED=0` and `-trimpath`. No `race` target: race runs only in CI.
- Comments state what the code does now. Keep those on ordering, ownership, signal timing and half-close; drop narration of field assignments.

## Out of scope
- README and `manual/`, including the error-message quotes (feature user-docs).
- Any behaviour change in production code: only tests, comments and the Makefile change.
- The other test commands in CLAUDE.md (integration `./internal/...`, e2e without `-count=1`): the user's file, not needed here.
- Comments the review doesn't name; no sweep of the codebase.

## Tasks

### 01-test-isolation
- **Status:** to do
- **Goal:** tests no longer read the developer's profile or bind host port 3000; the fake runner closes `c.Files`.
- **Touches:** cmd/masen/main_test.go, internal/hostrun/hostrun_test.go
- **Depends on:** none
- **Architecture:** Test commands
- **Done when:** no test in these files binds a fixed host port; `TestRunStubsReturn125` uses a temporary home and project; unit and integration tests pass, `hostrun` also with `-count=20`.

### 02-makefile
- **Status:** to do
- **Goal:** `make test` runs without `-race`; `make build` is the static build.
- **Touches:** Makefile
- **Depends on:** none
- **Architecture:** Components (`Makefile`), Tech stack (Build)
- **Done when:** `make test` and `make build` pass on this host; `build` uses `CGO_ENABLED=0` and `-trimpath`.

### 03-comments
- **Status:** to do
- **Goal:** fix the misleading comments in `control/wire.go`, `sandboxinit/sandboxinit.go`, `spec/check.go`, `spec/types.go` and `profile/import.go`.
- **Touches:** those five files, comments only
- **Depends on:** none
- **Architecture:** Components
- **Done when:** each comment matches the code; "feature 033" stays gone from `profile/load.go`; gofmt, vet and unit tests pass.
