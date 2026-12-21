# 03-prepare: memory

## Done
- spec.Prepare/Prepared replace spec.Check and ResolveMounts; Build takes Input.Profile Prepared (Cwd field removed).
- profile.validate keeps only mount path and mode checks; allow, env names and ports are checked in Prepare.
- hostrun.prepareProfile replaces checkProfile; run and save use it.

## Next
- Review and merge (main session).

## Decisions and open questions
- Error order kept: allow, env names, ports, masen's env names, mounts, overlap.
- Build refuses a Prepared made for another home folder.

## Parked ideas
