# 056-profile-per-folder-id: memory

## Current step
Plan steps 1-10, 12 done (profile pkg, hostrun, README). Step 11 (e2e) and 13 left.

## Done so far
- internal/profile: FileName/Path/Load/ReadForEdit per folder, profileId in Parse, Template/StarterText, tests.
- internal/hostrun: flags, dispatch, init.go/create.go stubs, tests (unit and integration tag).
- README: profileId in the two agent blocks.

## Next steps
- e2e harness and tests (tag e2e), then full test run, DONE.md.

## Decisions made
- Refused-folder message for --init/--create/--edit printed as `masen does not run in <esc folder>; ...` without the `masen: ` prefix; runs keep the old Refusal text.
- Header quotes folders with any non-printable rune (also U+2028).

## Open questions
none

## Test status
unit and integration (hostrun) pass.
