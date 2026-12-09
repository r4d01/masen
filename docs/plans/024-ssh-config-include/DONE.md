# 024-ssh-config-include: drop host Include lines from the generated ssh_config

Status: implemented

## Summary
The generated `/etc/ssh/ssh_config` is now the masen block followed by the host's file with every `Include` directive replaced by `# masen: dropped: <original line>`. The filter streams with `bufio.Reader.ReadBytes`, so there is no line-length limit. ssh works in the sandbox on stock Debian/Ubuntu again.

## Changes
- internal/bwrap/data.go: `dropIncludes`, `isInclude`; `generatedConfig` uses them.
- internal/bwrap/bwrap.go: `sshConfigHead` comment.
- internal/bwrap/data_test.go (new), internal/bwrap/args_test.go: unit and pipe tests.
- e2e/network_test.go: stale comment replaced; checks `# masen: dropped: ` in the sandbox file when the host file has an `Include`.
- README.md: *ssh and `known_hosts`* section.

## Tests run
- Lint command from the architecture: no output.
- `go test ./...`: pass. `go test -tags integration ./...`: pass.
- `go test -tags e2e -count=1 ./e2e/...`: pass (whole scope, including `TestNetSSHProxyCommand`), local Debian host.

## Changelog note
ssh, scp, rsync and git over SSH work in the sandbox on hosts whose `/etc/ssh/ssh_config` has an `Include` (stock Debian and Ubuntu). Settings from `/etc/ssh/ssh_config.d/` are not used in the sandbox.

## Deviations from the plan
- A bare `Include` with nothing after it (end of line) is also treated as an Include directive and dropped; the plan only names whitespace or `=`. A `\r` before the newline counts as whitespace.

## Follow-ups
- User to check that the CI `e2e` job is green after the merge.
