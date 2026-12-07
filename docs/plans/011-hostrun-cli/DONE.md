# 011-hostrun-cli: hostrun CLI

Status: implemented

## Summary
Added the hostrun command line: flag parsing, preflight checks (cwd, HOME, profile), the summary shown to the user, dry-run, and a run stub that the later sandbox features fill in.

## Changes
- internal/hostrun/flags.go, flags_test.go
- internal/hostrun/checks.go, checks_test.go
- internal/hostrun/hostrun.go, hostrun_test.go
- internal/hostrun/run.go (stub)
- go.mod (golang.org/x/term added)
- docs/plans/011-hostrun-cli/

## Tests run
- Unit tests for internal/hostrun passed (as reported to the user before confirmation).
- Not run by the developer: integration, e2e, race and cross-build scopes. The change adds no integration or e2e files.

## Changelog note
hostrun now has a command line with flags, a startup summary and a dry-run mode. Running a command is not yet wired up.

## Deviations from the plan
- An invalid --profile name is detected with profile.Path("/", name) and treated as a usage error (usage printed). A relative or empty HOME is a plain exit 125 error without usage.
- checkCwd skips the $HOME comparison when HOME is not absolute and leaves profile.Load to report it.
- docs/ARCHITECTURE.md's hostrun dependency list lacks golang.org/x/term. It is already in the plan Decisions.

## Follow-ups
- Planner: add golang.org/x/term to the hostrun dependencies in docs/ARCHITECTURE.md.
- Run integration, e2e, race and cross-build scopes on main after merge.
