# 040-menu: checkbox menu for --edit

Status: implemented

## Summary
New package `internal/menu`: a pure key decoder, pure drawing, and `Run`, which puts the input terminal in raw mode, shows the checkbox menu, and always restores the terminal (flush with `TCIFLUSH`, then `x/term.Restore`, in a `defer`). Only `Run`'s loop reads the input, with `unix.Poll` on the input and a private pipe fed by a signal goroutine; a pending `ESC` polls with a 100 ms timeout.

## Changes
- `internal/menu/decode.go`, `draw.go`, `menu.go` (new).
- `internal/menu/decode_test.go`, `draw_test.go` (unit), `menu_integration_test.go` (pseudo-terminal, build tag `integration`).
- No change to `go.mod` or `go.sum`; the package imports only the standard library, `x/term` and `x/sys/unix`.

## Tests run
- gofmt, `go vet` (plain, `integration`, `e2e` tags): clean.
- `go test ./...`: all ok.
- `go test -tags integration -count=20 ./...`: all ok.
- `go test -race -tags integration -count=3 ./internal/menu`: see result below in the report (run locally as a bonus; CI is the official Race run).

## Changelog note
none (internal package; the user-visible menu arrives with 043).

## Deviations from the plan
- On a hang-up (end of input) `Run` ignores a failed erase write, because the terminal is gone (write returns EIO); it returns `Cancelled` with no error. On Linux a read from a pseudo-terminal slave whose master closed returns EIO, which is treated as end of input.
- An `ESC` followed by any byte other than `[`, `O` or `ESC` is ignored together with that byte (the architecture's table lists it under "any other byte").
- Parameter bytes make an `ESC [ A` an ignored sequence only when a parameter byte (0x20-0x3f) came first, as for `ESC [ 1 ; 5 A`.

## Follow-ups
- 043 must build rows whose first word is the starter name (see PLAN decisions); the package documents this.
- The README (037/046) must say a SIGKILL can leave the terminal raw (`reset`), per the architecture.
