# 056-profile-per-folder-id: Profile per folder with profileId

Status: implemented

## Summary
One profile per folder (`project-<hash>.yaml`) with a required one-line `profileId`. Named profiles and `--profile` are gone. `--init` and `--create` are parsed with the exclusivity rule and dispatched (through `deps`) to stubs that exit 125. All three of `--init`, `--create` and `--edit` are refused in unsafe folders with `masen does not run in <folder>; work in a project folder below it`.

## Changes
- internal/profile: `FileName`, `Path(home, cwd)`, `Load(home, cwd)`, `ReadForEdit(home, cwd)`; `Profile` gets `ID`, `IDLine`, `IDComment`; `ErrNoProfileID`; `Parse` checks the one-line rule (`yaml.Node` position, line decoded alone); `Load` turns a missing id into a `*Refusal` with the fix; `Template(cwd)`, `StarterText(cwd, picked)` with the header without a name and the `profileId` line (`idLines` helper). `DefaultName` and `nameRE` removed.
- internal/hostrun: flags.go (no `--profile`, `--init`, `--create`, exclusivity naming the first of the three), hostrun.go (folder check first for all three, dispatch), edit.go (`editConfig{Home, Cwd}`), new init.go and create.go stubs.
- Tests: profile, hostrun (unit and integration tag), e2e harness (`writeProfile(t, yaml)` and `profilePath()`), new refusal tests (no profileId for run and `--dry-run`, `--profile` refused, other files not read), `--edit` in home refused.
- README.md: `profileId` line in the Claude Code and Codex yaml blocks.

## Tests run
- Lint: `test -z "$(gofmt -l .)" && go vet ./... && go vet -tags integration ./... && go vet -tags e2e ./...`: clean.
- Unit: `go test ./...`: pass.
- Integration: `go test -tags integration -count=20 ./...`: pass.
- End-to-end: `go test -tags e2e ./e2e`: pass (190 pass, 2 skipped: ownership tests need root).
- Cross-build: linux/amd64 and linux/arm64 `go build ./...`: pass.
- Vulnerabilities: govulncheck reports GO-2026-7052 (net/http/httputil ReverseProxy trailers) in the standard library of the local Go 1.27.4. Not related to this change; fixed by a newer Go toolchain.
- Race: not run locally (CI only).

## Changelog note
Breaking: profiles need a `profileId: "<folder>"` line (the refusal shows the exact fix). `--profile` and named profiles are removed; old `NAME.yaml` files are no longer read. `--init` and `--create` exist but are not available yet.

## Deviations from the plan
- The refused-folder message for `--init`, `--create` and `--edit` is printed as `masen does not run in ...` with no `masen: ` prefix (as written in the architecture); runs keep their existing refusal text.
- The header quotes the folder when it holds any non-printable rune (not only control characters), because U+2028 ends a YAML comment line; found by a round-trip test.
- `TestEditNamedProfileFromHome` became `TestEditInHomeRefused`.

## Follow-ups
- `--edit`'s save-time message for a missing `profileId` prints the raw `Parse` error with the path prefix; 064 should print `profileId is missing: add profileId: "<folder>"` as the architecture says.
- `initProfile` stub writes to `os.Stderr` directly (its signature has no writer, as the plan specifies).
- `--init=false --edit` names `--init` in the usage error; harmless edge case.
