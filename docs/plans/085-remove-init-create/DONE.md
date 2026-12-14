# 085-remove-init-create: Remove --init, --create and profileId

Status: implemented

## Summary
Removed `--init`, `--create`, `internal/menu`, profile cloning, the built-in starters, the empty template and the `profileId` field. `--edit` stays, with the new no-profile message. The session loop in hostrun has one flow (an existing profile); the `origin` type is removed.

## Changes
- internal/hostrun: flags.go, hostrun.go, session.go, edit.go and their tests; deleted init, create (code, unit and integration tests).
- internal/menu deleted.
- internal/profile: profile.go, load.go and tests; deleted clone, starter, template (and tests).
- internal/summary: no `ProfileID`; `Profile: <path>`; new no-profile line.
- e2e: harness, edit, refusals, noprofile tests; deleted init, create, starters tests.
- README: usage, "Editing profiles" (renamed from "Creating and editing profiles"), agent blocks, exit codes, Profiles, threat model.

## Tests run
- gofmt, `go vet ./...` with no tags, `integration` and `e2e`: clean.
- `go test ./...`: pass.
- `go test -tags integration ./internal/...`: pass.
- `go test -tags e2e ./e2e`: pass.
- govulncheck with go1.27.5: no called vulnerabilities.
- `grep -rn -i 'profileid\|--init\|--create\|internal/menu' --include=*.go . README.md`: no matches.

## Changelog note
Breaking: `--init`, `--create` and the `profileId` field are gone; a `profileId:` line is now an unknown field. `--edit` without a profile says `create one with masen --import <file or URL>`. The summary line is `Profile: <path>`.

## Deviations from the plan
- `yes` and `yesNo` were merged: `yes` checks `y`/`yes` itself.
- The unused `mode` parameter of the `fakeMain` test helper was removed.
- The `--edit` integration tests use a fixture with an existing profile (`oldText`) and check it is unchanged where they used to check that nothing was created.
- The README's "Profiles of refused folders" threat-model bullet was removed (it only described older versions).

## Follow-ups
- README does not describe `--import` yet beyond two quoted messages (086, 089). The agent blocks say to save the block as the folder's profile, which 089 should replace.
