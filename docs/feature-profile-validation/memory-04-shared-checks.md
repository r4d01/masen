# 04-shared-checks: memory

## Done
ResolveMounts in spec/paths.go (Build step 1 uses it); Check keeps its signature (baseline test) and checks values only; session.checkText runs Check, ResolveMounts, CheckOverlap; import refuses a project in the config folder before reading the template; README; tests.

## Next
Review, merge.

## Decisions and open questions
Check kept its signature because the baseline test calls it; mount path rules moved out of it.

## Parked ideas
Check's mounts parameter now only checks modes; feature simplify could drop it.
