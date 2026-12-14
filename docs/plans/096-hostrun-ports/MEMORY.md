# 096-hostrun-ports: memory
## Current step
2 (flags)
## Done so far
1: IPv6 test fix; TestIPv6Fallback PASSES (not skipped) on this host.
## Next steps
Plan steps 2-7.
## Decisions made
server and freePort helpers use net.JoinHostPort; skip only on EADDRNOTAVAIL.
## Open questions
## Test status
forward integration passes.
