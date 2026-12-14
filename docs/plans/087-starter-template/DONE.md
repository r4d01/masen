# 087-starter-template: Starter template

Status: implemented

## Summary
`templates/starter.yaml.tmpl` holds the starter profile for Claude Code, Codex, git and GitHub CLI. Unit tests keep it valid, equal to the README's four agent blocks, and check the `ImportText` decode cases for `${masen.WorkingDirectory}`.

## Changes
- templates/starter.yaml.tmpl (new)
- internal/profile/starter_template_test.go (new)

## Tests run
- `test -z "$(gofmt -l .)" && go vet ./... && go vet -tags integration ./... && go vet -tags e2e ./...`: ok
- `go test ./...`: ok
- A deliberate change of one template mode made the README test fail, as intended.

## Changelog note
none (the template becomes usable with `masen --import` once 086 is merged).

## Deviations from the plan
- The README comparison reads entries (mounts with modes, allow, env including commented alternatives) and ignores comment texts, because the README's comments differ from the template's.

## Follow-ups
- The README's Claude block comment for the credentials differs from the template's; 089 may align them.
