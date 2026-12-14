# 091-remove-dry-run: Remove --dry-run

Status: implemented

## Summary
Removed `--dry-run` and `bwrap.Shell`. Every run prints the summary and then runs the program; `masen true` shows the summary. `--dry-run` is now an unknown option (usage error, 125).

## Changes
- internal/hostrun: flags.go, hostrun.go and their tests.
- internal/bwrap: shell.go deleted, `TestShell` deleted, package comment.
- e2e: noprofile, devices, refusals, edit, import, process tests (`TestProcDryRun` deleted, `TestProcDryRunRefusals` is now `TestProcRunRefusals`).
- templates/starter.yaml.tmpl: opening comment says to run `masen true`.
- README.md: synopsis, option table, exclusivity sentence, examples, agent sections, profile moving.

## Tests run
- gofmt, go vet (plain, integration, e2e tags): clean.
- go test ./...: pass. go test -tags integration ./internal/...: pass. go test -tags e2e ./e2e: pass.
- govulncheck (go1.27.5): no called vulnerabilities.
- The grep from the acceptance criteria finds nothing.

## Changelog note
Breaking: `--dry-run` is removed. Run `masen true` to see the warning and summary.

## Deviations from the plan
- `--dry-run` was dropped from the usage-error cases instead of being tested as unknown, because the criteria forbid any test naming it; `--bogus` covers the unknown-option path.
- Exclusivity cases in hostrun tests also use `--mount` in place of `--dry-run`.

## Follow-ups
docs/ARCHITECTURE.md, docs/VISION.md and older docs/plans still mention `--dry-run`; the owning agents handle them.
