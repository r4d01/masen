# 067-readme-per-folder-profiles: README for per-folder profiles

Status: implemented

## Summary
README.md rewritten for per-folder profiles: usage, a new "Creating and editing profiles" section (`--init`, `--create`, `--edit`), agent sections, Profiles with `profileId` and a migration note, exit codes and threat model additions. Messages were copied from internal/hostrun, internal/profile and internal/summary.

## Changes
README.md only. The section anchor changed from `#editing-profiles` to `#creating-and-editing-profiles`; all links updated.

## Tests run
- `go test ./internal/profile/` (README test): ok
- `gofmt -l .`: clean; `go vet ./...`: clean
- `grep -- '--profile\|named profile\|NAME.yaml' README.md`: only the migration note.

## Changelog note
The README now documents `masen --init`, `--create` and `--edit` and the migration (add `profileId`; `--profile` and named profiles are gone; moved folders need `masen --init` again).

## Deviations from the plan
None. Example profile paths use `project-0123456789abcdef0123456789abcdef.yaml`.

## Follow-ups
Check the cancel message wording of `--init` menus once against a real terminal (quoted from code, not run).
