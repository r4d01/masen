# 012-user-docs: User documentation

Status: implemented

## Summary
Rewrote `README.md` to cover everything the plan's criteria list: prominent warning, the name's story with Lucknor's full epigraph and the vision's sentence, install and build, CLI, exit codes, reserved names, profiles and permissions, the default view, mounts, network allowlist, refused-request list, terminal sessions, ssh `known_hosts`, threat model and limitations.

## Changes
- `README.md` (only file changed, plus this folder).

## Tests run
- Lint: `test -z "$(gofmt -l .)" && go vet ./... && go vet -tags integration ./... && go vet -tags e2e ./...` passes.
- Commands in the README checked locally (bubblewrap 0.12.0, temporary HOME): `CGO_ENABLED=0 go build -trimpath -o masen ./cmd/masen`, the arm64 cross-build, `-h` (exit 0), `--dry-run` with a sample profile (the example output is a shortened copy of it), `--mount` with replacement of `$HOME` and `/etc/machine-id` (summary shows "replaces default"), real runs (`true` exits 0, `sh -c 'exit 7'` exits 7, a missing program exits 127), and the refusals quoted in the README: group-writable profile, folder, symlinked profile, extra hardlink, missing named profile, home as current folder, `--mount /proc`, `--mount ~/.config:rw`, usage error with no program (all 125). Not run by hand: the 1 MiB refusal, ownership, signal forwarding and the refused-request list (covered by existing tests; the README text follows the code).

## Changelog note
The README now documents masen in full: install, usage, profiles, mounts, network, terminal behaviour, exit codes and the threat model.

## Deviations from the plan
- The summary marks replaced defaults with the text "replaces default"; the README says so. The architecture says "marks as replaced".
- The `hidden in /etc` list shown on a machine omits entries that do not exist (e.g. `/etc/hostid`); the README lists the full built-in list with "only those that exist".
- The `git clone <repository-url>` placeholder is used because the README doesn't know the final URL.

## Follow-ups
- None. 023 will change where the `- control channel` entry appears; the README does not state it.
