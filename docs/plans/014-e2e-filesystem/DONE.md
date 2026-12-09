# 014-e2e-filesystem: End-to-end tests of the filesystem view

Status: implemented

## Summary
Added `e2e/filesystem_test.go`: end-to-end tests of the filesystem view against real bubblewrap, covering every acceptance point (default view, all four mount modes for folders and files from the profile and from `--mount`, nested overrides, missing and duplicate paths, rename protection, hidden `/etc` files, empty discarded home, entries at default paths, refused and allowed mount paths, symlink check, and host listing comparisons on every run). Each mount case runs twice, once via a profile and once via `--mount`.

## Changes
- `e2e/filesystem_test.go` (new; every identifier prefixed `fs`/`TestFS`). No other file touched.

## Tests run
- Lint (`gofmt`, `go vet` plain, `integration`, `e2e` tags): pass.
- `go test -tags e2e -count=1 ./e2e/...` on the development machine (bubblewrap 0.12.0): pass, 4 runs in a row, 0 skipped. 10 `overlay` tests ran (folder 2, file 2, nested overlay parent 2, rename protection 2, default-path `.: overlay` 2) and passed.
- Mutation check: removing `a/b/c: ro` from the rename-protection test makes it fail (`a moved`).

## Changelog note
none

## Deviations from the plan
- Rename protection: when `mv` of a protected tree fails, coreutils may leave a copy of the folder in the (writable) project (`mv` falls back to copy, then fails to delete). The test therefore asserts that the protected tree (`a`) is unchanged and nothing moved, instead of that the whole project listing is unchanged. The plan's "host tree is unchanged" cannot hold literally because of that copy.
- Hidden `/etc` entries missing on the host are skipped with a `t.Logf` line in the test (masen itself skips them silently).

## Follow-ups
- None for components. The `/var`, `/opt`, `/srv` absence check is skipped for a folder the test's temporary home lives under (only when `TMPDIR` points there).
