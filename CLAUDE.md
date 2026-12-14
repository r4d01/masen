# masen

Go CLI that runs coding agents in a bubblewrap sandbox. Entry point `cmd/masen`, code in `internal/`, end-to-end tests in `e2e/`.

## Docs and workflow

- `docs/VISION.md` (product-manager), `docs/ARCHITECTURE.md` (architect), `docs/PLAN.md` (planner) are each owned by one dev-team agent. Change them through that agent.
- Features are `NNN-name` in `docs/PLAN.md`. Each is built on `feature/NNN-name` in a worktree under `../masen-worktrees/`, and ends with `docs/plans/NNN-name/DONE.md`.
- Merge features into `main` one at a time with `--no-ff`, running `git pull --ff-only` first and the tests after each merge.
- Push or release only when the user asks.

## Tests

Read `docs/ARCHITECTURE.md` "Testing scopes" for the full list.

```sh
test -z "$(gofmt -l .)" && go vet ./... && go vet -tags integration ./... && go vet -tags e2e ./...
go test ./...                              # unit
go test -tags integration ./internal/...   # integration
go test -tags e2e ./e2e                    # end-to-end (needs bwrap)
GOTOOLCHAIN=go1.27.5 go run golang.org/x/vuln/cmd/govulncheck@latest ./...
```

- `-race` runs only in CI: ThreadSanitizer fails on this arm64 host.
- `TestRefOwnership` skips without root.
- Build releases with Go 1.27.5 or newer (standard-library vulnerabilities in 1.27.4).

## Rules

- Profiles are per folder: `~/.config/masen/project-<hash>.yaml`. They are created with `masen --import <.yaml.tmpl path or https URL>` and changed with `masen --edit`.
- No backward compatibility (no release yet): no code, message, test or README note exists only to say that something was removed.
- Never mount masen's own config folder `rw`.
- Error messages are quoted in the README and checked by tests. Change both together.
- Code, comments and tests never refer to `docs/VISION.md`, `docs/ARCHITECTURE.md`, `docs/PLAN.md` or `docs/plans/`, and no test reads them. Comments state the rule themselves. Tests may read the README.
