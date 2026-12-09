# 041-profile-starters: Built-in starting profiles

Status: implemented

## Summary
Added the built-in starting profiles `Claude` and `Codex` as Go data, `Starters()` and `StarterText`, which renders and merges the picked starters into the editor's first text. `Template` now describes the five modes including `dev` and shows `#  /dev/ttyACM0: dev`. The header code is shared (`header`).

## Changes
- internal/profile/starter.go (new): types, data, `Starters`, `StarterText`, `render`.
- internal/profile/starter_test.go (new): combination tests, renderer tests with synthetic starters, panics, README match test.
- internal/profile/template.go: shared `header`, five-mode text, `dev` example.
- internal/profile/template_test.go: five modes and `dev` example test.

## Tests run
- `gofmt -l .`, `go vet ./...` (also with `integration` and `e2e` tags): clean.
- `go test ./...`: all packages pass.

## Changelog note
none (internal; the menu that uses it comes with 040 and 043).

## Deviations from the plan
- The `dev` example in the template is a comment, so it needs no change to `Parse` (042 adds `dev`).
- Commented-out lines that repeat an earlier starter's entry are written as `# <entry>  # (listed under X)`.

## Follow-ups
- README's Codex env comment and starter comment wording differ slightly (only decoded content is compared, as specified).
