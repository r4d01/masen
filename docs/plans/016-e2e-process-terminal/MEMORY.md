# 016-e2e-process-terminal: memory

## Current step
Implementation complete; waiting for the user's confirmation before DONE.md.

## Done so far
e2e/process_test.go (TestProc*), e2e/testdata/ttyprobe/main.go. Lint and End-to-end pass locally (bwrap 0.12.0, legacy_tiocsti=1, TIOCSTI allowed and read back).

## Next steps
After confirmation: write DONE.md (Status implemented), delete MEMORY.md, commit.

## Decisions made
- Go helper ttyprobe (built into t.TempDir with CGO_ENABLED=0, mounted ro with --mount).
- The sandbox also sets PWD (not in the plan's list of masen-set names); the environment test expects it.
- Terminal output is parsed from "R:key=value" lines (the summary quotes the script).
- A dry run's bwrap line contains the program text, so "program did not run" is checked via the marker file (listing), not by text.

## Open questions
None.

## Test status
Lint ok; go test -tags e2e -count=1 ./e2e/... ok; TestProc* count=5 ok.
