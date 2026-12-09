# 046-e2e-edit-starters: End-to-end test of the starting-profile menu

Status: implemented

## Summary
New e2e file with a pseudo-terminal helper and two tests: `--edit` of a new profile picking `Claude` (editor sees the starter text, `y` saves, dry run shows the Claude hosts), and Esc (exit 125, nothing created, termios unchanged).

## Changes
- e2e/starters_test.go (new; identifiers prefixed `start`). No other file changed.

## Tests run
- Lint (gofmt, go vet default, integration, e2e tags): clean.
- `go test -tags e2e -count=1 ./e2e/...`: ok.
- `go test -tags e2e -count=5 -run TestStart ./e2e/`: ok.

## Changelog note
none

## Deviations from the plan
None. The `cancelled;` check matches `cancelled; ` and ` not changed` separately rather than the full path.

## Follow-ups
none
