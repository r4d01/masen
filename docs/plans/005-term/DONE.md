# 005-term: Pseudo-terminal relay

Status: implemented

## Summary
Added `internal/term`, a pseudo-terminal relay. It puts the host terminal in raw mode and relays I/O between the host and a pty pair. Stop and Restore return the host terminal to its original state.

## Changes
- internal/term/pty.go
- internal/term/relay.go
- internal/term/term_test.go (unit)
- internal/term/term_integration_test.go (integration)

API: `Start(stdin, stdout, stderr) (*Relay, error)`, `Stdin/Stdout/Stderr`, `Stop()`, `Restore()`.

Design notes: host stdin is read with poll(2) on stdin plus a stop pipe, so Stop never closes host stdin. Host output goes to the first terminal among stdout, stderr, stdin. Stop closes the relay's own slave so the master drains and reports EIO, and a 100 ms read deadline bounds the wait.

## Tests run
- gofmt, go vet (plain, integration and e2e tags): pass
- go test: pass
- go test -tags integration -count=3: pass
- go test -race: could not run on this host. ThreadSanitizer reports an unsupported VMA range.

## Changelog note
none (internal building block, no user-visible change yet).

## Deviations from the plan
None.

## Follow-ups
- Run the race detector on a host that supports it (for example CI on amd64).
