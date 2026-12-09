# 047-e2e-devices: End-to-end tests of devices

Status: implemented

## Summary
New `e2e/devices_test.go` covering the `dev` mode, the device refusals, the `overlay` FIFO refusal and the completeness of `spec.DevNodes` against bubblewrap's `/dev`. No harness or other test file changed; every identifier starts with `device`/`Device`.

## Changes
- `e2e/devices_test.go` (new): `TestDeviceDevMode` (profile and flag; opens a symlink to /dev/null, summary line with `dev` and `character device`, note once), `TestDeviceOpenRealDevice`, `TestDeviceFolderNodev`, `TestDeviceRefusals` (8 subtests, marker file must not exist), `TestDeviceOverlayFIFO` (run and dry-run; the refusal comes before any bubblewrap version check, so no `needOverlay`), `TestDeviceDevListComplete` (no terminal and pseudo-terminal; imports `internal/spec`).

## Tests run
- `go test -tags e2e -count=1 -run TestDevice -v ./e2e/`: all pass, no skips on the development machine (`/dev/fuse` and `/dev/net/tun` both exist and are 0666, so OpenRealDevice used `/dev/fuse` and FolderNodev ran).
- `-count=5` on the new tests: pass.
- `go test -tags e2e -count=1 ./e2e/...`: pass.
- Lint command (gofmt, vet, vet integration, vet e2e): no output.
- The `/dev` list test found no node missing from `spec.DevNodes`.

## Changelog note
none

## Deviations from the plan
- In the pseudo-terminal case masen's own warning and summary share the terminal output, so the listing is taken after the last `devlist-begin` line that the script prints first. Same check otherwise.

## Follow-ups
none
