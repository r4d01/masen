# 051-edit-starting-line-menu-width: starting line from hostrun, menu width count

Status: implemented

## Summary
`menu.Run` now only erases its lines at the end and writes nothing else; `finalLine` and the first-word rule are gone. `hostrun` prints `masen: starting from <Starter.Names>` (or `the empty template`) after an Enter result, through the pure helper `startingLine`. `cut` counts printable ASCII as 1 column and every other rune as 2, cutting at whole runes.

## Changes
internal/menu/draw.go, draw_test.go, menu.go, menu_integration_test.go; internal/hostrun/edit.go, edit_test.go.
edit_integration_test.go unchanged (no case expects the line).

## Tests run
- Lint (gofmt, go vet with no tags, integration, e2e): clean.
- `go test ./internal/...`: pass.
- `go test -tags integration -count=1 ./internal/...`: pass.
- `go test -tags e2e -run TestStart ./e2e/...`: pass (TestStartClaude, TestStartEsc).
- Race: not run; ThreadSanitizer is unsupported on this machine (VMA range). CI runs it.

## Changelog note
none (the `masen: starting from …` line looks the same).

## Deviations from the plan
- An existing TestCut case changed: `cut("héllo wörld", 6)` is now `héll` because `é` counts 2 columns by the new rule.

## Follow-ups
none
