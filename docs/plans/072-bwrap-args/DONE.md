# 072-bwrap-args: Remove repeated blocks in Args

Status: implemented

## Summary
`Args` now calls one helper, `mountArgs`, per mount. The `data` error block and the `rw`/`overlay` cases appear once. `mustParse` panics on a bad constant.

## Changes
internal/bwrap/bwrap.go, internal/bwrap/check.go.

## Tests run
- gofmt, go vet (plain, integration, e2e tags): clean
- go test ./...: pass
- go test -tags e2e ./e2e: pass

## Changelog note
none

## Deviations from the plan
- `mountArgs(m, home, fileCount)` returns `(argv, files, remountRO, err)`: it needs the home folder, the number of files already open (for descriptor numbers) and a flag for the final read-only remount. It does not name the mount in its errors; `Args` adds "mount <dest>: " with `%w`, so the text is unchanged.
- No test files changed: the existing golden tests already pass. No test for the `mustParse` panic was added (constants only).

## Follow-ups
none
