# 043-hostrun-edit-starters: --edit starting-profile menu and `save it unchanged?`

Status: implemented

## Summary
`--edit` of a new profile now offers the starting-profile menu when stdin and stderr are terminals, starts from the merged starter text, and asks `save it unchanged? [y/N]` when that text comes back unchanged. Signals are caught right after `ReadForEdit`, before the menu and before the editing folder exists.

## Changes
- internal/hostrun/edit.go: `editEnv` gains `isTerminal` and `menu`; `starterRows`; step 3 (menu, outcomes and messages per the plan); notify moved earlier; shared `ask` helper for `edit again?` and `save it unchanged?`.
- internal/hostrun/edit_test.go: `TestStarterRows`.
- internal/hostrun/edit_integration_test.go: fixture gets `isTerminal`/`menu` stand-ins (default: no terminal, menu call fails the test); new tests for every item of the Integration scope's starting-text and `dev` cases.

## Tests run
- `go test ./...`: ok.
- `go test -tags integration -count=20 ./internal/hostrun`: ok.
- `go test -tags e2e -count=1 -run TestEdit ./e2e/...`: ok.
- `go vet`: clean. `golangci-lint` is not installed here, so Lint was only `go vet` and `gofmt -l`.
- Race: not run; the local kernel is unsupported by ThreadSanitizer ("unsupported VMA range"). Left to CI.

## Changelog note
Creating a new profile with `masen --edit` on a terminal now shows a menu of starting profiles (for example Claude) and opens the editor on the combined text; accepting it unchanged asks `save it unchanged? [y/N]`. Without a terminal the empty template is used as before.

## Deviations from the plan
None. The integration `run` helper now sets `Cwd` to the home folder (it was empty) so starter text can be compared; existing tests are unaffected.

## Follow-ups
- README text for the menu is planned in 048.
