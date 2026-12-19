# Simplify

## Why
The review found code that only tests use, and extra steps that hide simple rules: five custom flag types in `flags.go`, and the project folder checked up to three times in `checks.go`. Removing them shortens the host side and makes each rule easier to read. Users notice no change.

## Design
- **Dead code:** delete `spec.AllowList.Match` and its test. Delete `EnvVar.From`, `EnvSource` and its three constants; the env tests check only names, values, order and unset names. Production gets a plain host `fsys` with no `root`; the rooted version and its symlink walker move to a `_test.go` file. Inline `control.Sandbox.send` into `SendConn`.
- **flags.go:** `--mount` and `--port` use `fs.Func` and collect raw strings. `parseMount` still runs after `Parse`, so its messages aren't wrapped by the flag package and stay unchanged. Replace the `fs.Visit` map with `fs.NFlag() > 1`. Keep `editFlag` (with `IsBoolFlag`), `importFlag` and `entrypointFlag`: they track order, counts and their own errors.
- **checks.go:** `rwPaths` returns only the distinct sources of rw mounts other than the project. `CheckOverlap` and `checkExecutable` take the project once as their own argument, so it stays protected with `.:ro` and `.:overlay`. The first error for each case stays the same.
- No error text, README quote or behaviour changes. Existing tests stay, except the ones that check deleted fields.

## Out of scope
- Test fixes, Makefile and misleading comments (feature test-hygiene).
- README and `manual/` (feature user-docs).
- Exceptions the review keeps: separate copy-error handling in `pipe.Join` and proxy CONNECT; different missing-path handling in the profile overlap check and in mount resolution.
- Merging the two identical `within` helpers in `hostrun` and `profile` (parked in `docs/IDEAS.md`).

## Tasks

### 01-dead-code
- **Status:** to do
- **Goal:** Remove `spec.AllowList.Match`, `EnvVar.From` with `EnvSource` and its constants, the production `rootFS.root` (the rooted fsys moves to a `_test.go` file) and `control.Sandbox.send`, one commit per group.
- **Touches:** internal/spec/, internal/control/sandbox.go
- **Depends on:** none
- **Architecture:** Components, Test commands
- **Done when:** none of these names exist outside tests; the invalid-allow-list test, the env tests (names, values, order, unset) and the real-filesystem smoke test pass; all test commands pass.

### 02-flags
- **Status:** to do
- **Goal:** Use `fs.Func` for `--mount` and `--port`, and `fs.NFlag()` instead of the visited-name map.
- **Touches:** internal/hostrun/flags.go, internal/hostrun/flags_test.go
- **Depends on:** none
- **Architecture:** Components, Test commands
- **Done when:** only `editFlag`, `importFlag` and `entrypointFlag` remain as flag types; the existing flag tests (option order, `--edit=false`, missing arguments, help, forwarding) pass unchanged; all test commands pass.

### 03-checks
- **Status:** to do
- **Goal:** Pass the project folder once, plus only the distinct rw mount sources other than the project, to `CheckOverlap` and `checkExecutable`.
- **Touches:** internal/hostrun/checks.go, internal/hostrun/hostrun.go, internal/hostrun/checks_test.go
- **Depends on:** 02-flags (same package)
- **Architecture:** Components, Test commands
- **Done when:** a test shows `rwPaths` returns neither the project nor duplicates; a masen or bwrap binary inside the project is still refused with `.:ro` and `.:overlay`; error texts are unchanged; all test commands pass.
