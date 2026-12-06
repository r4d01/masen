# 003-profile: Profile location, checks and decoding

Status: implemented

## Summary
The `internal/profile` package: locates profiles under `$HOME/.config/masen/`, checks the file and folders, decodes strictly, validates every value, and provides the profile-folder overlap check. Refusals use one `Refusal` type that names the path and the fix.

## Changes
`internal/profile/{profile.go,location.go,refusal.go,load.go,overlap.go,profile_test.go}`. Imports only the standard library, `go.yaml.in/yaml/v3` and `golang.org/x/sys/unix`. `go.mod` is unchanged.

## Tests run
- Lint (full command incl. integration and e2e vet tags): clean.
- Unit `go test ./...`: pass. Integration `go test -tags integration ./...`: pass (no integration tests of its own).
- Cross-build amd64 and arm64: pass.
- govulncheck: no vulnerable code is called. On the branch it reports 1 vulnerability in a required module that the code doesn't call: GO-2026-5024 in `golang.org/x/sys@v0.41.0` (fixed in v0.44.0). On `main` it reports none, because no package imports `x/sys` there yet, so the finding appears now that `profile` imports it. It is not a pre-existing finding in the code.

## Changelog note
none

## Deviations from the plan
None. Decisions the plan left open or didn't mention:
- Folder checks follow symlinks (`stat`) and check the target's owner and mode. A symlinked `~/.config` or `~/.config/masen` is not refused there; `CheckOverlap` refuses it when it leads into the current folder or an `rw` mount.
- `CheckOverlap` uses its own symlink resolver, so dangling symlinks (target not yet created) are followed too.
- Profile size limit of 1 MiB (not in the plan): a larger file is refused.
- An empty mount mode is normalised to `ro` at decode time.
- The owner check uses `os.Geteuid()`; the uid is injectable in the internal `load`/`checkFile` for tests.
- Bare IPv6 literals such as `::1` are accepted as allow entries; with a port they need brackets.

## Follow-ups
- Bump `golang.org/x/sys` to v0.44.0 or newer (GO-2026-5024), a `go.mod`/`go.sum` change outside this plan's files. Not reachable from masen's code today. The Planner should assign it (e.g. to 011, which already touches `go.mod`).
- `spec` validates allow entries again, as planned; its parser should accept the same forms as `profile`'s validator.
