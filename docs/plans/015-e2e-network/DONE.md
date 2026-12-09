# 015-e2e-network: end-to-end network tests

Status: implemented

## Summary
End-to-end tests for the network proxy path, in `e2e/network_test.go`. One test, TestNetSSHProxyCommand, fails because of a real bug in the sandbox (see Follow-ups). The user accepted this outcome.

## Changes
- `e2e/network_test.go` (new). No component changed.

## Coverage
- TestNetCurlHTTP: curl over HTTP through the proxy.
- TestNetCurlHTTPS: curl over HTTPS through the proxy.
- TestNetGitHTTPS: git over HTTPS.
- TestNetSSHProxyCommand: ssh through the proxy command (FAILS, see Follow-ups).
- TestNetRefusals: refused destinations and requests.
- TestNetUpstreamFailure: upstream failure is reported.
- TestNetNoDNSNoDirectConnections: no DNS and no direct connections from inside.
- TestNetAbstractSocketUnreachable: abstract unix sockets are unreachable.

## Tests run
- Lint: clean.
- e2e: all TestNet* pass except TestNetSSHProxyCommand (stable failure over 4 runs).
- No overlay tests.

## Changelog note
none

## Deviations from the plan
TestNetSSHProxyCommand is left failing on purpose; it exposes a real bug rather than a test defect.

## Follow-ups
- Bug behind TestNetSSHProxyCommand: inside the sandbox ssh exits 255 with "Bad owner or permissions on /etc/ssh/ssh_config.d/20-systemd-ssh-proxy.conf". The generated /etc/ssh/ssh_config keeps the host file's `Include /etc/ssh/ssh_config.d/*.conf`, and root-owned files show up as nobody in the user namespace, so ssh refuses them. This breaks ssh, scp, rsync and git over SSH on stock Debian/Ubuntu. The CI e2e job will fail the same way on ubuntu-latest.
- The fix touches internal/spec or internal/bwrap. How the generated config treats `Include` is an Architect-level choice. The Planner schedules it.
