# 033-profile-edit-support: memory

## Current step
Plan steps 1-7 done; waiting for user feedback and confirmation.

## Done so far
Parse, ReadForEdit, Template, Save, Conflict, checked.mode; tests in edit_test.go and template_test.go.

## Next steps
On user confirmation: write DONE.md (Status: implemented), delete MEMORY.md, commit.

## Decisions made
- Parse's over-size error text is "<problem>. Fix: <fix>" (no path), sharing constants with the Refusal.
- Save's tests use unexported save(..., uid, afterChecks).

## Open questions
None.

## Test status
Lint OK; go test ./... OK; profile -count=20 OK. -race cannot run on this machine (ThreadSanitizer VMA), CI covers it.
