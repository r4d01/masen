# 057-spec-missing-path-fix: missing mount path error gives the fix

Status: implemented

## Summary
A missing mount path now fails Build with the entry, the missing path (`... does not exist`) and the fix `create it (for a folder: mkdir -p <path>) or remove the entry`, `<path>` being the entry's expanded, cleaned path. Dangling symlink chains get the same fix.

## Changes
- internal/spec/symlink.go: `notExistError` type returned by `resolve`.
- internal/spec/build.go: Build appends the fix when the error is `notExistError`.
- internal/spec/build_test.go, symlink_test.go: tests for missing file, folder below existing one, `--mount` path, dangling chain.

## Tests run
Lint, `go test ./...`, `go test -tags integration ./internal/...`, `go test -tags e2e ./e2e/`: all pass.

## Changelog note
Errors for missing mount paths now say how to fix them.

## Deviations from the plan
None.

## Follow-ups
None.
