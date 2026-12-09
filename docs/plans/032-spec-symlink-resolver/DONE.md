# 032-spec-symlink-resolver: Symlink chain resolver

Status: implemented

## Summary
masen now resolves each configured path with one component-by-component resolver that records every symlink met, including links inside targets and in chains. Every recorded link is checked against the writable folders, and the resolved path is the mount's source.

## Changes
- internal/spec/symlink.go: `walk` replaced by `resolve`; `checkLinks` takes the entry's expanded path and adds the "reached through" message for links met inside a target.
- internal/spec/build.go: step 2 of `Build` uses `resolve`.
- internal/spec/symlink_test.go (new): resolver and chain tests.
- e2e/filesystem_test.go: `TestFSSymlinkChain`.
- fs.go, selfBinds and README.md untouched.

## Tests run
- Lint command from the architecture: OK.
- `go test ./...`: OK.
- `go test -tags e2e -count=1 ./e2e/...`: OK. `TestFSSymlinkChain` fails on the old code and passes now.
- `go test -race ./internal/spec`: fails locally with "FATAL: Found 39 - Supported 48" (ThreadSanitizer vs kernel ASLR, environmental); CI runs Race.

## Changelog note
Security fix: a symlink planted in a writable folder is now refused even when it is reached only through another link (for example `~/trusted-alias` -> `project/planted` -> `~/private`). masen exits 125 before any sandbox starts and names the planted link.

## Deviations from the plan
None.

## Follow-ups
- Race still needs a pass in CI.
- 037 updates the README symlink paragraph for chains.
