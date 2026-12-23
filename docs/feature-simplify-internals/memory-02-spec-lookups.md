# 02-spec-lookups: memory

## Done
- Test for replaced mounts committed alone.
- env.go: hostEnv map, new buildEnv. build.go: byDest index map.
## Next
- Report to the user. No merge before the user agrees.
## Decisions and open questions
- Duplicate listed names with different origins: the old code used the last origin, the new code uses the first. Prepare never gives duplicates, so no user can see it.
## Parked ideas
