# 086-hostrun-import: masen --import in hostrun and README

Status: implemented

## Summary
`masen --import <source>` creates the current folder's profile from a `.yaml.tmpl` template (local file or `https://` URL) through the editor flow shared with `--edit`. An unchanged imported text asks `Imported profile has not been modified. Do you want to use it anyway? [y/N] `. The README documents the command and its messages.

## Changes
- internal/hostrun/flags.go: `--import` flag (`importFlag`, counts uses, own empty-value error), `editFlag`, `commandFlags` (the first of the two names the "takes no other option" message), missing-value mapping, usage text.
- internal/hostrun/hostrun.go: `deps.importProfile`, refused folders and dispatch for `--import`.
- internal/hostrun/import.go (new): `importProfile`/`importWith`, steps 2 to 4 before signals are caught.
- internal/hostrun/session.go: `imported` field, the unchanged-text question, `editEnv.readSource` (production `source.Reader{}.Read`).
- Tests: flags_test.go, hostrun_test.go, edit_integration_test.go (fixture: `importSrc`, `readSource` failing the test by default), import_integration_test.go (new).
- README.md: synopsis, option table, usage-error text, new section *Creating a profile*, exit codes, signals.

## Tests run
- gofmt, `go vet ./...`, with `-tags integration` and `-tags e2e`: clean.
- `go test ./...`: pass.
- `go test -tags integration ./internal/...`: pass.
- `go test -tags e2e ./e2e`: pass.
- govulncheck (Go 1.27.5): 0 vulnerabilities affecting the code.

## Changelog note
New: `masen --import <file or URL>` creates the current folder's profile from a `.yaml.tmpl` template after you edit it.

## Deviations from the plan
- The refused-source, refused-folder-for-`--import` and current-folder (`HOME`, `/tmp`) cases: the current-folder refusal runs in `main` (unit-tested with `--import`), not in `importWith`, so the integration tests cover the profile-folder refusal and source refusals only.
- The missing-value case is detected by the flag package's "needs an argument" error together with `--import` being the last argument.
- The `edit_test.go` prompt-answer test (`TestYes`) already covers both prompts' parsing, so it is unchanged.

## Follow-ups
- 089 replaces the README's *Running coding agents* wording that still says to save a block as the profile.
