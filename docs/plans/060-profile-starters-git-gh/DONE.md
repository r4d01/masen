# 060-profile-starters-git-gh: Git and GitHub CLI starters, Claude session line

Status: implemented

## Summary
`Starter` has `Notes`, `MountLine` has `ClaudeFolder`. Claude gets three new mounts (`~/.claude.json` and `~/.claude/settings.json` as overlay, and the folder's session folder as rw) and two notes. New starters `Git` and `GitHub CLI`. `claudeProject` builds the session folder name. The README's agent sections match.

## Changes
- internal/profile/starter.go, starter_test.go
- README.md (*Running coding agents* only)
- e2e/starters_test.go

## Tests run
- Lint (architecture command): clean.
- `go test ./...`, `go test -tags integration -count=1 ./...`, `go test -tags e2e -count=1 ./e2e`: all pass.

## Changelog note
`--init`/`--edit` offer two more starting profiles, `Git` and `GitHub CLI`, and `Claude` now also mounts `~/.claude.json`, `~/.claude/settings.json` and the folder's session folder (create it with `mkdir -p` first).

## Deviations from the plan
- The two Claude notes are two `Notes` elements, each written as one comment line (the architecture's example wraps the second).
- The Git comment reads "your identity and settings; some setups use ~/.config/git/config; adapt" so it ends with `adapt`.
- Only the README's Claude "unknown" list lost its `~/.claude.json` mention; the `--profile` command examples in the README are left for 067.

## Follow-ups
None.
