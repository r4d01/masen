# 017-e2e-refusals: End-to-end coverage of profile and current-folder refusals

Status: implemented

## Summary
End-to-end tests for profile-file refusals, profile-folder refusals, ownership, profile-folder overlap and unsafe current folders. Every refusal case checks exit 125, the path and the fix in stderr, and that host listings are unchanged.

## Changes
- `e2e/refusals_test.go` (new): helpers `refRun` (runs in a given folder), `refWantRefused`, `refWantOK`, `refWrite`; tests `TestRefProfileFile` (symlink, hardlink, 0664, 0646, over 1 MiB refused; 0600, 0755 accepted; each with `--profile` and the default `project-<hash>.yaml`), `TestRefProfileFolders` (profile folder, `.config`, `$HOME` with 0770 and 0707), `TestRefOwnership`, `TestRefProfileFolderOverlap` (`--mount` of `~/.config` and `~/.config/masen` with `rw` refused, `ro` and `overlay` work; current folder `~/.config` with the profile folder present and missing), `TestRefUnsafeCurrentFolders` (`$HOME`, its parent, `/`, `/usr`, `/etc`, `/tmp`, `/run`).
- The test imports `internal/profile` for `DefaultName` (allowed: same module).

## Tests run
- `test -z "$(gofmt -l .)" && go vet ./... && go vet -tags integration ./... && go vet -tags e2e ./...`: clean.
- `go test -tags e2e -count=1 ./e2e/...`: ok (38 passing subtests in `TestRef*`, 2 skips).

## Changelog note
none

## Deviations from the plan
- `TestRefOwnership` skips unprivileged (chown to another user is impossible); it runs only as root. The gap is the plan's expected one.
- The over-1-MiB refusal is not a `Refusal` with a fix: the message names the path and the limit only ("larger than 1048576 bytes"), so the test checks path and problem, not a fix.
- `.config/masen:overlay` is also tested for the overlap `--mount` case (skipped on older bubblewrap).

## Follow-ups
- The oversize-profile error has no "Fix:" part, unlike the other profile refusals; the Planner may want to consider adding one.
