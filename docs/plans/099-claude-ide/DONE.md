# 099-claude-ide: Claude Code VS Code link

Status: implemented

## Summary
With `claude: ide: true`, masen picks the VS Code window of the current folder once at start from `~/.claude/ide/<port>.lock`. `__init` listens on the sandbox's `127.0.0.1:<port>`, and the host connects each connection only to the host's `127.0.0.1:<port>`. The lock folder is mounted `ro` (origin `claude: ide`) unless the user's own entry decides, and a lock folder the sandbox could write is refused.

## Changes
- internal/profile: `Claude` section with the strict `IDEFlag`; starter test for the commented `claude:` block.
- internal/ide (new): `Dir`, `Find`/`find`, `Link`; unit tests and the link integration test (fake WebSocket server).
- internal/control: VS Code message, `NewListener(f, ide)`, `IDE()`, `SendIDE()`, shared `MaxConns`; callers updated.
- internal/spec: `IDE` type, `Input.IDEDir`/`Input.IDE`, `Spec.IDE`, `OriginIDE`, port clash, added mount, writable-folder check (`ide.go`).
- internal/sandboxinit: `--ide-port`, second listener before `started`, `Relay(l, send)`.
- internal/bwrap, internal/summary, internal/hostrun: argument, `IDE:` line, wiring and link lifetime.
- templates/starter.yaml.tmpl, README.md, e2e/ide_test.go (new).

## Tests run
- `test -z "$(gofmt -l .)" && go vet ./... && go vet -tags integration ./... && go vet -tags e2e ./...`: clean.
- `go test ./...`: all pass.
- `go test -tags integration ./internal/...`: all pass.
- `go test -tags e2e ./e2e`: pass (bwrap available).
- `GOTOOLCHAIN=go1.27.5 go run golang.org/x/vuln/cmd/govulncheck@latest ./...`: no vulnerabilities affecting the code.
- go.mod and go.sum unchanged. README messages compared with the real binary.

## Changelog note
New profile option `claude: ide: true` links Claude Code in the sandbox to the VS Code window that has the current folder open. Off by default. It lets the sandbox read every VS Code window's token in `~/.claude/ide` and use the chosen window's editor channel; see the README threat model.

## Deviations from the plan
- `summary.Info` also has `Folder` (the current folder), because the `IDE: no VS Code window for <folder>` line needs it and `Spec` doesn't hold the folder. The architecture lists only the profile path, found flag, `IDE` and `Spec` for `Info`.
- The writable-folder check also covers an `rw` mount whose source holds the resolved lock folder, reached at its place under that mount unless a nearer mount covers it. This is how `~/.claude` as a symlink into the current folder is caught while `~/.claude: rw` plus `~/.claude/ide: ro` stays accepted. Not in the architecture's wording as a separate rule.
- Decided by the user: with ide on, a current folder that is `~/.claude/ide` or a folder above it is always refused (window or not, folder existing or not), even though the added `ro` mount would be the nearest mount. The architecture's nearest-mount wording would have accepted it with a window.

## Follow-ups
- ARCHITECTURE.md, `summary` section: add `Folder` to the description of `Info`.
- The 10-second dial in `ide.Link` isn't cancelled by `Close`, so `Close` can wait that long on a hung dial (loopback dials fail at once in practice).
