# 034-readme-usage-agents: README usage and agent examples

Status: implemented

## Summary
The README's *Usage* section now shows runs under a named and the default profile, `--mount`, `--profile` and `--dry-run`, plus a *Running coding agents* subsection with a Claude Code and a Codex profile, both marked as not yet run under masen. The network section, threat model and limitations describe the NAT64 policy, and the over-1-MiB refusal has its fix hint.

## Changes
- `README.md`
- `docs/plans/034-readme-usage-agents/DONE.md`

## Tests run
- Lint: `gofmt -l`, `go vet ./...`, with `-tags integration` and `-tags e2e`: pass.
- Every Usage command (named profile, default profile, `--mount`, `--dry-run`, both agent profiles) run as `--dry-run` against a `masen` built from `main`, with a temporary HOME: output matches the README.
- The agents themselves were not run (no test scope covers them).

## Changelog note
The README now explains how to run a program under a profile and gives unverified example profiles for Claude Code and Codex. It also documents that host-name entries never permit internal addresses, that local-use NAT64 addresses are refused, and that a network-chosen NAT64 prefix can't be recognised.

## Deviations from the plan
None.

## Follow-ups
- The Codex example uses an nvm path (`~/.nvm/versions/node/v24.0.0`) as an adaptable placeholder; the architecture gives no concrete path.
- Unconfirmed claims that are the Developer's inference, to check in the manual run (038):
  - With `overlay` on the credentials file, a lost refresh may force a login again on the host.
  - A single bind-mounted credentials file may behave differently if the agent rewrites it by rename (not listed in the README's unknowns).
- 037 edits README.md next (`--edit`, symlink paragraph).
