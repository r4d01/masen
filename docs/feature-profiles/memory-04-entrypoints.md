# 04-entrypoints: memory

## Done
- spec: Prepare removed; allow and env carry an origin; PrepareSources only.
- hostrun: prepareProject prepares top level and each entrypoint; run and --inspect use the entrypoint's grants.
- summary: source labels for allow and env; PrintPlan lists entrypoints with use.
- --inspect --entrypoint NAME prints the run summary.
- Manual: profiles.md, entrypoints.md, usage.md. e2e: profiles_test.go.

## Next
- Wait for user approval, then merge.

## Decisions and open questions
- manual/recipes.md still has the "every entrypoint shares" text; task 05 owns it.

## Parked ideas
