# 037-readme-edit: memory

## Current step
README edited and committed; waiting for the user's confirmation.

## Done so far
- All README sections of the plan changed (Usage, Editing profiles, Exit codes, Profiles, Default view, Symlinks, Threat model, agent examples one sentence).
- Every message copied from a run of a binary built from main (4ef679e) with a temporary private HOME.
- Lint passes.

## Next steps
After the user confirms: write DONE.md (Status: implemented), delete MEMORY.md only, commit, check `git show --stat HEAD`.

## Decisions made
- Mount path in the symlink message is the expanded absolute path, as the real binary prints it.

## Open questions
None.

## Test status
Lint OK.
