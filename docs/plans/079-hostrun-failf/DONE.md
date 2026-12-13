# 079-hostrun-failf: one error helper for hostrun

Status: implemented

## Summary
`failf(w, format, a...)` in hostrun.go prints `masen: ` + text and returns 125. Every "print, then 125" pair in main, run, edit, init, session and create uses it. `deps.create` is now `func(editConfig) int`, with stdout and stderr in `createEnv`.

## Changes
internal/hostrun: hostrun.go, run.go, edit.go, init.go, session.go, create.go, hostrun_test.go, create_test.go, create_integration_test.go.

## Tests run
gofmt, three vets, unit, integration (and -count=20 for internal/hostrun), e2e, govulncheck with GOTOOLCHAIN=go1.27.5: all pass; no called vulnerability.

## Changelog note
An error that masen prints for a failed start (for example, the current folder cannot be found) now has control characters escaped.

## Deviations from the plan
None. `createWith(cfg, env)` takes the writers from `createEnv`. The "<path> not changed" line after declining to reopen has no `masen: ` prefix, as before, so it stays a plain Fprintf.

## Follow-ups
None.
