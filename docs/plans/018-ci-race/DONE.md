# 018-ci-race: CI race detector step

Status: implemented

## Summary
Added a Race step to the check job in the CI workflow so the race detector runs on every CI run.

## Changes
- .github/workflows/ci.yml: new Race step (2 lines).

## Tests run
- Workflow YAML parses.
- Lint passes locally.
- The Race step has NOT been run anywhere yet. The local arm64 host cannot run the race detector. Its result will be checked on the first CI run after the merge.

## Changelog note
none

## Deviations from the plan
None.

## Follow-ups
- Check the Race step on the first CI run after the merge. List any race found in control, term, connect, spec or profile here for the Planner.
