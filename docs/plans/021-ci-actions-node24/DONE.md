# 021-ci-actions-node24: Move CI actions off Node.js 20

Status: implemented

## Summary
The four `uses:` lines in `.github/workflows/ci.yml` (both jobs) now use `actions/checkout@v7` and `actions/setup-go@v7`, both Node.js 24 actions. Nothing else in the file changed.

## Changes
- `.github/workflows/ci.yml`: `actions/checkout@v4` -> `@v7`, `actions/setup-go@v5` -> `@v7` (twice each).

## Versions and sources (looked up 2026-12-09)
- `actions/checkout`: latest release v7.1.0; `action.yml` at v5, v6 and v7 has `runs.using: node24`. v7.0.0 notes: blocks checking out fork PRs for `pull_request_target` / `workflow_run`, ESM migration; neither affects this workflow (triggers are `push` and `pull_request`). v6 changed credential persistence to a separate file; no effect, no step uses git credentials.
- `actions/setup-go`: latest release v7.1.0; `action.yml` at v5 is `node20`, at v6 and v7 `node24`. v6.0.0 notes: breaking toolchain handling changes and Node 24 (runner >= v2.327.1; `ubuntu-latest` is newer). v7.0.0 notes: ESM migration and dependency bumps only. `go-version: stable` is unchanged.
- Sources: `raw.githubusercontent.com/actions/<action>/<tag>/action.yml` and `gh api repos/actions/<action>/releases`.

## Tests run
- Lint (`test -z "$(gofmt -l .)" && go vet ./... && go vet -tags integration ./... && go vet -tags e2e ./...`): passed.

## Changelog note
none

## Deviations from the plan
Plan expected v5/v6 or newer; v7 for both is the current major, chosen to avoid another bump soon.

## Follow-ups
To be checked by the user: the first CI run after the merge must pass in both jobs (`check`, `e2e`) and show no Node.js 20 deprecation annotation. The Developer can't see that run before the merge.
