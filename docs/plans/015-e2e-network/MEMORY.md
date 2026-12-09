# 015-e2e-network: memory

## Current step
e2e/network_test.go written; waiting for the user's decision on the failing ssh test, then DONE.md.

## Done so far
All plan steps implemented in e2e/network_test.go. Lint OK. End-to-end: all TestNet* pass except TestNetSSHProxyCommand.

## Next steps
Write DONE.md (Status per user's decision), delete MEMORY.md, commit.

## Decisions made
Identifiers prefixed `net`/`TestNet`. TestNetSSHProxyCommand left failing: real bug, see below.
Bug: ssh in the sandbox exits 255 with "Bad owner or permissions on /etc/ssh/ssh_config.d/20-systemd-ssh-proxy.conf" because the generated ssh_config keeps the host's `Include /etc/ssh/ssh_config.d/*.conf` and root-owned files appear as nobody in the user namespace. Fix is not small (internal/spec, internal/bwrap, architecture decision) so it is a Follow-up.

## Open questions
Status for DONE.md given one failing test.

## Test status
Lint OK; e2e: 1 failure (TestNetSSHProxyCommand), stable over 4 runs.
