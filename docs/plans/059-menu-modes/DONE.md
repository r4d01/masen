# 059-menu-modes: Menu modes

Status: implemented

## Summary
`menu.Run` now takes a `Mode` (`Checkbox` or `Single`). It draws no help line of its own; the title may have several lines, each cut to the width, and the redraw and erase counts follow the title's line count. `Single` has no boxes, ignores Space, and Enter returns exactly the cursor row. hostrun passes `menu.Checkbox` and the two-line title, so the starter menu looks as before.

## Changes
- internal/menu/menu.go, draw.go: `Mode`, new `Run` signature, `state.apply(k, mode)`, `state.result(mode)`, `lines`, `frame` and `erase` by line count; `hint` removed.
- internal/menu/draw_test.go, menu_integration_test.go: unit and pseudo-terminal tests (Single: draw, Space ignored, Enter, cancels, signal, multi-line title cut and counts).
- internal/hostrun/edit.go, edit_integration_test.go: new signature and title; one test asserts mode and both title lines.

## Tests run
- `go vet ./...`, `go vet -tags integration ./...`, `gofmt -l .`: clean (no golangci-lint installed locally).
- `go test ./...`: pass.
- `go test -tags integration -count=20 ./internal/menu ./internal/hostrun`: pass.
- Race scope not run (CI only).

## Changelog note
none (internal; the `--edit` starter menu looks as before).

## Deviations from the plan
None. Lint was run as gofmt and go vet only.

## Follow-ups
None.
