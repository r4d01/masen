# 070-menu-loop: Readable menu loop

Status: implemented

## Summary
`menu.Run` is easier to read, with the same output and signature. The signal goroutine ends through a `stopped` channel, the self-pipe is a `wakePipe` type, `frame` takes four parameters, and read errors are wrapped and tested with `errors.Is`.

## Changes
- internal/menu/wakepipe.go (new): `wakePipe` with `Fd`, `Wake`, `Close` (nil or zero value is "not open", `Close` twice is safe).
- internal/menu/menu.go: `stopped` channel instead of `sync.WaitGroup`, `wakePipe`, `errors.Is`, `fmt.Errorf("read: %w", err)`.
- internal/menu/draw.go: `frameOpts{mode, width, color, redraw}`; `frame(title, rows, st, opts)`. `first` became its inverse `redraw`.
- internal/menu/draw_test.go: `frame` call sites only.

## Tests run
- gofmt, `go vet` (plain, integration, e2e tags): clean.
- `go test ./...`: pass.
- `go test -tags integration -count=20 ./internal/menu`: pass.
- `go test -tags e2e ./e2e`: see report to the user.
- Race and govulncheck not run here (CI).

## Changelog note
none

## Deviations from the plan
`first` is replaced by `redraw` (its inverse) inside `frameOpts`, so the zero value is the first frame.

## Follow-ups
none
