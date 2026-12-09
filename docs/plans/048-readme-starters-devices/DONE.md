# 048-readme-starters-devices: README for starters and devices

Status: implemented

## Summary
README.md now documents the starting-profile menu, the built-in `Claude` and `Codex` starters, the `save it unchanged?` prompt, the signal behaviour during the menu (and `reset` after SIGKILL), the `overlay` type refusal, the `dev` mode and a new *Devices* subsection.

## Changes
- README.md only: usage table, *Editing profiles* (menu, merged-text excerpt from a real `StarterText` output, save-unchanged prompt, signals, exit codes), the quoted mode error and the profile-format comment (`..., rw, dev`), *Running coding agents* (one sentence), *Mounts* (`dev` row, overlay refusal), new *Devices* subsection, *Exit codes* 125 row. The two agent markers and yaml blocks are untouched.

## Tests run
- Lint command from ARCHITECTURE.md: clean.
- `go test ./...`: all packages pass, including the starters-match-README test in `internal/profile`.
- Quoted texts checked against code; the overlay FIFO refusal was reproduced with a built masen.

## Changelog note
The README now describes the starting-profile menu for `masen --edit`, the Claude and Codex starting profiles, and device mounts with the `dev` mode.

## Deviations from the plan
None. The dev-on-folder text shows an example path in place of `<path>`; the merged-text excerpt is shortened.

## Follow-ups
The README's Threat model section was not changed; the Planner may check whether it should mention devices (outside this plan's criteria).
