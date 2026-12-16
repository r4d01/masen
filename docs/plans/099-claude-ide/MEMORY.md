# 099-claude-ide: memory

## Current step
8: starter template
## Done so far
Steps 1-7 committed (profile, ide, control, spec, sandboxinit, bwrap/summary, hostrun) with tests.
## Next steps
8 template + test; 9 e2e/ide_test.go; 10 README; 11 all checks + DONE.md
## Decisions made
- summary.Info gained Folder (deviation: needed for "no VS Code window for <folder>")
- spec.IDE type {Dir, Lock, Port}; Input.IDE *IDE, Input.IDEDir
- writable check: nearest mount by dest + rw below + rw mount whose source holds resolved dir unless a nearer mount covers it
## Open questions
## Test status
unit + integration pass for steps 1-7
