# 004-control: Control channel

Status: implemented

## Summary
The `internal/control` package: a `SOCK_SEQPACKET` channel between host and sandbox. The host side is a hardened `net.Listener` (`Listener`) with `Started()`, `Done()`, `Refused()` and `SendSignal`. The sandbox side (`Sandbox`) has `SendConn`, `SendStarted` and `RecvSignal`. `Pair` and `SetCloexec` create the channel and fix up inheritance.

## Changes
internal/control/{wire.go,pair.go,host.go,sandbox.go,wire_test.go,integration_test.go}. The package imports only the standard library and `golang.org/x/sys/unix`.

## Tests run
- Lint (`gofmt`, `go vet` with no tag, `integration` and `e2e`): clean.
- Unit `go test ./...`: pass.
- Integration `go test -tags integration -count=3 ./...`: pass. Covers `started` (and a second one being malformed), descriptor passing with data both ways, `FD_CLOEXEC` on received descriptors, refusal of a non-socket, datagram, `AF_INET` and `SOCK_SEQPACKET` descriptor, two descriptors in one message, `MSG_CTRUNC`, oversized packets, malformed and unknown messages, the 256 cap with slot release (and double `Close` freeing one slot), signals, and `RecvSignal` errors on close and on malformed input.
- Not run: `-race` (ThreadSanitizer is unsupported on this kernel's address layout), `govulncheck` (no new dependencies).

## Changelog note
none

## Deviations from the plan
- `ReadMsgUnix` already receives with `MSG_CMSG_CLOEXEC`; a test confirms it, so no `recvmsg` fallback was needed.
- Added `NewListener(*os.File)`, `NewSandbox(*os.File)` and `NewSandboxFD(int)` constructors, and exported `MaxConns`. The accepted connection type embeds `*net.UnixConn`, so the proxy can still use `CloseWrite`.
- The listener counts connections that are queued but not yet accepted toward the 256 cap.
- Flaky `TestConnectionCap` fixed (failed about 6 of 10 runs with `refused = 0, want 1`). Cause: `takeConn` closed a refused connection before incrementing the refused counter, so the peer could see EOF and read `Refused()` first. Fix in `internal/control/host.go`: increment before closing, in all refusal paths. Verified with `go test -tags integration -count=30 ./internal/control/` (pass).

## Follow-ups
- `go.mod` still marks `golang.org/x/sys` as `// indirect`; 011 owns `go mod tidy`.
- 013 must pass the sandbox end via `exec.Cmd.ExtraFiles`, and 010 must call `SetCloexec` on it first.
