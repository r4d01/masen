# 03-merge: memory

## Done
Code, tests and manual are done. Waiting for review.

## Next
Merge after the user agrees.

## Decisions and open questions
- `Prepare` stays as a wrapper for one top-level source, so internal/project tests (task 02) compile. `PrepareSources` is the real function.
- Allow and env entries have no source label in the summary.

## Parked ideas
- Remove the `Prepare` wrapper after 02 and 04 are merged.
