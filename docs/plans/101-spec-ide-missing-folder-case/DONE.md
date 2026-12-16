# 101-spec-ide-missing-folder-case: fix the missing-folder test case

Status: implemented

## Summary
In `TestIDEWritableLockFolder`, the case `cwd claude, folder missing` now runs with `~/.claude` present and `~/.claude/ide` absent. Its setup removes the lock folder and asserts with `os.Lstat` that it does not exist, before `Build`. The impossible case `cwd ide folder, folder missing` is removed.

## Changes
- internal/spec/ide_test.go (test only; no production change)

## Tests run
- Lint (gofmt, vet, vet integration, vet e2e): pass
- `go test -count=1 ./...`: pass
- `go test -count=1 -tags integration ./internal/...`: pass
- `go test -count=1 -tags e2e ./e2e`: pass
- govulncheck with go1.27.5: exit 0, 0 affecting the code, 1 module-only finding (accepted GO-2026-5024)

## Changelog note
none

## Deviations from the plan
None. The case's `setup` removes the folder (the shared branch still creates it) instead of a new struct field; same effect.

## Follow-ups
None.
