# 019-profile-ipv6-brackets: Profile refuses bare IPv6 allow entries

Status: implemented

## Summary
The profile package's allow-entry validation now refuses bare IPv6 literals (without brackets), so it agrees with `spec.ParseAllow` on these entries.

## Changes
- internal/profile/profile.go: `validAllow` refuses bare IPv6.
- internal/profile/profile_test.go: added `TestAllowBareIPv6` and `TestAllowAgreesWithSpec`.

## Tests run
- `go test ./...`: pass.
- `go vet ./...`: pass.
- `gofmt`: clean.
- golangci-lint is not installed locally, so gofmt and go vet were the only lint scope.

## Changelog note
Profiles with a bare IPv6 address in an allow entry (for example `::1:443`) are now refused. Write IPv6 entries in brackets, for example `[::1]:443`.

## Deviations from the plan
None.

## Follow-ups
- The profile package accepts the bracketed zone entry `[fe80::1%eth0]`, which `spec.ParseAllow` refuses. It is left out of the agreement test. The Planner should decide which side changes.
