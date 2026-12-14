# 096-hostrun-ports: memory
## Current step
6 (README)
## Done so far
1: IPv6 fix, TestIPv6Fallback PASSES. 2-5: flags, hostrun, run, tests done.
## Next steps
Step 6 README, then 7 all scopes, DONE.md.
## Decisions made
server and freePort helpers use net.JoinHostPort; skip only on EADDRNOTAVAIL.
## Open questions
## Test status
forward integration passes.
