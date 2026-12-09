# 025-profile-size-fix-hint: over-1-MiB profile refusal names the fix

Status: implemented

## Summary
A profile larger than 1 MiB is now refused with a `*Refusal` (path, problem keeping the limit in bytes, fix `shorten the profile to 1 MiB or less`). Exit code 125 unchanged; the read limit is still `maxSize+1`.

## Changes
- internal/profile/load.go: the size check returns `&Refusal{...}`.
- internal/profile/profile_test.go: `TestTooLarge` checks exactly 1 MiB accepted, 1 MiB + 1 refused with the `*Refusal` fields and exact message.
- e2e/refusals_test.go: "larger than 1 MiB" case (named and default) checks the fix text.

## Tests run
- Lint command from ARCHITECTURE: OK.
- `go test ./...`: all pass.
- `go test -tags e2e -count=1 ./e2e/...`: only `TestNetSSHProxyCommand` fails, the known failure on `main` (ssh `Include` of root-owned drop-in), fixed by 024. `TestRefProfileFile` larger-than-1-MiB cases pass.
- Integration scope not run (no code it covers changed).

## Changelog note
An over-1-MiB profile error now says how to fix it: "Fix: shorten the profile to 1 MiB or less".

## Deviations from the plan
None.

## Follow-ups
README list item may later add "(shorten it to 1 MiB or less)" when another feature touches the README (per PLAN decisions).
