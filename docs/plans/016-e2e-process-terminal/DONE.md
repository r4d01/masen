# 016-e2e-process-terminal: End-to-end tests for process and terminal behaviour

Status: implemented

## Summary
End-to-end tests that run the real masen binary and check environment handling, exit codes, signal forwarding, terminal behaviour and dry-run output. A small helper program (`ttyprobe`) runs inside the sandbox to report what it sees on its terminal.

## Changes
- `e2e/process_test.go` (new): the end-to-end tests (TestProc*).
- `e2e/testdata/ttyprobe/main.go` (new): helper program run inside the sandbox.

## Tests run
- Lint: clean.
- e2e suite: all pass.
- `TestProc*` with `-count=5`: passes.
- TIOCSTI is allowed on the dev machine (`dev.tty.legacy_tiocsti=1`), so the injected byte was read back from the sandbox's own terminal.

## Changelog note
none

## Deviations from the plan
- The sandbox also sets `PWD`, which is not in the plan's list; the environment test expects it.
- Terminal output is parsed from lines starting with `R:`, because masen's summary quotes the script and would otherwise confuse the parsing.
- The dry-run "program did not run" check uses the marker-file listing, because the printed bwrap line contains the program text.

## Follow-ups
- The `dev.tty.legacy_tiocsti` value on CI is not known yet. After a CI run shows it, add it to the docs/plan (the TIOCSTI test result depends on it).
