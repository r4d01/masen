# 002-spec: memory

## Current step
All 8 plan steps implemented and committed; waiting for the user's confirmation. After it: write DONE.md (Status: implemented), delete this file, commit.
## Done so far
internal/spec: types.go, fs.go (rootFS for tests), allow.go, env.go, paths.go, symlink.go, build.go and tests.
## Next steps
DONE.md after user confirms.
## Decisions made
- Input struct (Profile, CLI, Allow, EnvKeys, Cwd, Env, Masen, unexported fs for tests). HOME comes from Env.
- Test host access: unexported fsys; rootFS resolves symlinks inside a temp root; virtual absolute paths.
- Bare IPv6 without brackets is rejected (more than one colon).
- Home is a default "hide" dir mount; /tmp, /run, /dev, /proc are not in Mounts. If cwd == home, cwd (rw) wins.
- Symlink check: component's literal or physical (resolved parent) path strictly inside cwd or an rw dest/source.
- Self-bind Mode = writable parent's mode; Source = parent source + relative path.
- Masen path required (error if empty). "~user" is an error.
## Open questions
none
## Test status
Lint and `go test ./...` pass.
