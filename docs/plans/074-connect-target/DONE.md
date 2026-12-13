# 074-connect-target: Small clarity fixes in `__connect`

Status: implemented

## Summary
`checkTarget` checks that the port is digits only before `strconv.Atoi`. `escape` has a comment saying why it is a smaller copy of `summary.Escape`.

## Changes
internal/connect/connect.go, internal/connect/connect_test.go (new bad-port cases `+1`, `-1`, ` 1`; `0`, `65536` and `+22` already existed).

## Tests run
gofmt, go vet (plain and integration tags), go test ./internal/connect, go test -tags integration ./internal/connect: all pass.

## Changelog note
none

## Deviations from the plan
None.

## Follow-ups
None.
