# 020-profile-ipv6-zone: Profile refuses IPv6 zones in allow entries

Status: implemented

## Summary
`validAllow` now refuses bracketed IPv6 addresses with a zone (`[fe80::1%eth0]`, with or without a port), matching `spec.ParseAllow`. The error comes from the profile check and names the profile's path.

## Changes
- internal/profile/profile.go: zone check in the bracket branch of `validAllow`.
- internal/profile/profile_test.go: added `TestAllowZone`; both zone entries added to `TestAllowAgreesWithSpec`.

## Tests run
- `go test ./...`: pass.
- `go vet ./...`, `gofmt -l`: clean.
- golangci-lint is not installed locally, so gofmt and go vet were the only lint scope.

## Changelog note
A profile allow entry with an IPv6 zone, such as `[fe80::1%eth0]`, is now refused with a message naming the profile.

## Deviations from the plan
None.

## Follow-ups
None.
