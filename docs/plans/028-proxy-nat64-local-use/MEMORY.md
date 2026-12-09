# 028-proxy-nat64-local-use: memory

## Current step
Implemented and tested; awaiting user confirmation before DONE.md.
## Done so far
filter.go: nat64Loc blocked whole, with comment. filter_test.go updated.
## Next steps
User confirms, then write DONE.md (Status: implemented), delete MEMORY.md.
## Decisions made
none
## Open questions
none
## Test status
go vet, go test ./..., go test -tags integration ./internal/proxy pass. golangci-lint not installed locally.
