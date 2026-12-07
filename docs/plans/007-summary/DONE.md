# 007-summary: Warning, run summary and refusal list

Status: implemented

## Summary
Added `internal/summary`: the isolation warning, the run summary (mounts, environment, network), terminal-escape sanitising of untrusted text, colour handling, and the refusal list. Default mounts are grouped by Origin, Hidden, Generated, Symlink and Dest; mounts from a profile or the CLI are always listed individually. The environment is shown as one line of names, and unset names are marked "(unset)".

## Changes
- internal/summary/warning.go, escape.go, style.go, summary.go, refusals.go
- internal/summary/summary_test.go

## Tests run
- gofmt and go vet (3 tag sets): clean
- go test ./...: all packages pass, including internal/summary

## Changelog note
The run summary and refusal list now show what the sandbox exposes and what it blocked. Untrusted text in them has terminal escape sequences neutralised.

## Deviations from the plan
- Layout wording: the user confirmed the layout wording as implemented (one-line environment, "(unset)" marker, default mounts grouped and user mounts listed individually).

## Follow-ups
- For 013: map `proxy.Refused()` and the control channel's refused count into `summary.Refusal`, and pass terminal/`NO_COLOR` detection into `UseColor`.
