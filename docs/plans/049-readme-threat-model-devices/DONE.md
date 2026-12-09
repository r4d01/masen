# 049-readme-threat-model-devices: README threat model covers devices

Status: implemented

## Summary
The README's *Threat model and known limitations* now covers devices, matching the vision and the *Devices* subsection.

## Changes
README.md only: the "Anything you mount or pass" bullet names a device (`dev`, a block device exposes the whole disk or partition) and links to Devices; a new Known limitations bullet (after toolchains) on device existence, re-enumeration and host permissions/groups (`dialout`).

## Tests run
- `go vet ./...`: clean; `gofmt -l .`: clean
- `go test ./...`: all packages ok (includes the starters-match-README test)

## Changelog note
The README's threat model now mentions devices (block devices expose the whole disk; devices must exist at start).

## Deviations from the plan
None. Lint was go vet and gofmt; golangci-lint is not installed here.

## Follow-ups
None.
