# 071-proxy-handler: Proxy handler readability

Status: implemented

## Summary
`ServeHTTP` parses the target once through `target`, the context value is read through `checkedFrom`, and `refuse`/`badGateway` were simplified. No behaviour change.

## Changes
internal/proxy/handler.go only.

## Tests run
gofmt, go vet (plain, integration, e2e tags); `go test ./...`; `go test -count=20 ./internal/proxy`; `go test -tags integration -count=20 ./internal/proxy`; `go test -tags e2e ./e2e`. All passed.

## Changelog note
none

## Deviations from the plan
None. In `Rewrite`, a missing checked value clears the outgoing host so the transport fails the request (502 through the error handler).

## Follow-ups
None.
