# 050-menu-decoder-control-bytes: Menu decoder: control bytes always count

Status: implemented

## Summary
`Decoder.Feed` now drops a pending escape sequence when a control byte (below 0x20) arrives after ESC or inside `ESC [` / `ESC O`, and decodes that byte from the ground state. `ESC ESC` keeps its rule (Esc, second ESC pending).

## Changes
- internal/menu/decode.go
- internal/menu/decode_test.go (new table rows)

## Tests run
- `go vet ./internal/menu`, `gofmt -l`: clean.
- `go test ./internal/menu`: ok (unit and pseudo-terminal integration).
- `go test -race`: not runnable on this host (ThreadSanitizer unsupported VMA range); left to CI. golangci-lint not installed here.

## Changelog note
In the `--edit` menu, Enter, Ctrl-C, Ctrl-D and Esc now always work, even right after a stray escape prefix.

## Deviations from the plan
None.

## Follow-ups
None.
