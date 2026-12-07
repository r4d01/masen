# 011-hostrun-cli: memory

## Current step
Implementation and tests done; waiting for user confirmation before writing DONE.md.

## Done so far
hostrun.go, flags.go, checks.go, run.go (stub), tests, go mod tidy (only the three // indirect comments dropped).

## Next steps
On confirmation: write DONE.md (Status: implemented), delete MEMORY.md, commit.

## Decisions made
- Invalid --profile name detected with profile.Path("/", name) (usage error); relative HOME is a plain 125.
- checkCwd skips the HOME comparison when HOME isn't absolute (profile.Load then reports it).

## Open questions
none

## Test status
Lint, Vulnerabilities (exit 0, module-only finding), Unit all pass.
