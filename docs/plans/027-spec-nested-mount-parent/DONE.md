# 027-spec-nested-mount-parent: Nested mount parent for rename protection

Status: implemented

## Summary
`selfBinds` now takes the nearest enclosing folder mount of any mode as the parent and creates self-binds only under an `rw` or `overlay` parent, so a self-bind never undoes a `ro` or `hide` parent.

## Changes
- internal/spec/build.go (`selfBinds`, comment)
- internal/spec/build_test.go (`checkSelfBinds` invariant, called from `fixture.build` and every successful direct `Build`; *TestRenameProtection* updated, new cases)
- e2e/filesystem_test.go (`TestFSRestrictiveParent`, cases `ro` and `hide`)

## Tests run
- Lint command from ARCHITECTURE: clean
- `go test ./...`: pass
- `go test -tags integration ./...`: pass
- `go test -tags e2e -count=1 ./e2e/...`: pass; `TestFSRestrictiveParent` fails against the old `build.go` (checked)
- Race: not run locally (CI only on this machine)

## Changelog note
Security fix: a nested entry under a read-only or hidden folder mount (for example `a: ro` with `a/b/secret: hide`) no longer makes the folders between them writable inside the sandbox.

## Deviations from the plan
None. Cases `rw → ro → hide` and `rw → hide → ro` are written with explicit mounts under `a` in the test (the `rw` is the current folder).

## Follow-ups
None.
