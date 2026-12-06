# 002-spec: Spec package (mounts, env, allowlist)

Status: implemented

## Summary
Added `internal/spec`, which turns a profile, CLI flags, allowlist entries, env keys, cwd and env into a sandbox spec: mounts, filtered environment and allowed network targets. It has no side effects beyond reading the host filesystem.

## Changes
New files in `internal/spec/`: `types.go`, `fs.go`, `allow.go`, `env.go`, `paths.go`, `symlink.go`, `build.go`, plus tests for allow, env and build.

## Tests run
- Lint: passes.
- `go test ./...`: passes.

## Changelog note
none (internal package, no user-visible change yet).

## Deviations from the plan
Decisions made where the plan was silent:
- Input struct holds Profile, CLI, Allow, EnvKeys, Cwd, Env, Masen and an unexported fs used by tests. HOME comes from Env.
- Tests access the host through an unexported `fsys`. `rootFS` resolves symlinks inside a temp root and uses virtual absolute paths.
- Bare IPv6 without brackets is rejected (more than one colon).
- Home is a default "hide" dir mount. /tmp, /run, /dev and /proc are not in Mounts. If cwd == home, the cwd (rw) mount wins.
- Symlink check: a component whose literal or physical (resolved parent) path is strictly inside cwd or an rw dest/source is flagged.
- Self-bind Mode is the writable parent's mode; Source is the parent source plus the relative path.
- The masen path is required (error if empty). "~user" is an error.

## Follow-ups
For the Planner:
- /tmp, /run, /dev and /proc are not in Mounts, so the sandbox backend (or a later feature) must provide them.
- HOME is taken from Env, so callers must pass it explicitly.
- `go.mod` tidy remains assigned to 011.
- A stray untracked `internal/spec/.build.go.swp` (editor swap file) exists in the worktree; it is not committed.
