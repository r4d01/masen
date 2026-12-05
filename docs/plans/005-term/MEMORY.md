# 005-term: memory

## Current step
Implementation and tests done; waiting for user confirmation before writing DONE.md and deleting this file.

## Done so far
internal/term/{pty.go,relay.go}, unit tests (term_test.go) and integration tests (term_integration_test.go). Lint, unit and integration pass.

## Next steps
On user confirmation: write DONE.md (Status: implemented), delete MEMORY.md, commit.

## Decisions made
- Host stdin is read with poll(2) on stdin + a stop pipe, so Stop never closes host stdin.
- Host output goes to the first terminal among stdout, stderr, stdin.
- Stop closes the relay's own slave so the master drains and reports EIO; a 100 ms read deadline bounds the wait.
- API: Start(stdin, stdout, stderr) (*Relay, error); Stdin/Stdout/Stderr; Stop(); Restore().

## Open questions
None.

## Test status
gofmt, go vet (plain, integration, e2e tags), go test, go test -tags integration -count=3: all pass. -race unavailable on this host (TSan VMA unsupported).
