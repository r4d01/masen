# 013-hostrun-run: memory

## Current step
All plan steps 1-10 done; step 11 (full local run) done. Waiting for the user's confirmation before DONE.md.

## Done so far
- run.go (runWith/runEnv/toSummary/exitCode), run_test.go, run_integration_test.go (fake bwrap)
- connect/relay_integration_test.go, sandboxinit/controlfd_test.go, bwrap comment, TestRealRunStub removed
- e2e/harness_test.go, e2e/smoke_test.go, ci.yml e2e job

## Next steps
- Write DONE.md (delete this file) once the user confirms.

## Decisions made
- Listener's refused count is its own summary entry (method "-", host "control channel"), so `others` stays the proxy's number.
- Serve returning net.ErrClosed (channel ended before p.Close) is not an error.

## Open questions
- TestTrueUnderPTY fails: `init: controlling terminal: operation not permitted` (exit 125). Follow-up for the Planner (010 fix: __init is not a session leader, so TIOCSCTTY fails; likely needs setsid).

## Test status
Lint, Unit, Integration (-count=20), Cross-build, govulncheck pass. E2E: all pass except TestTrueUnderPTY.
