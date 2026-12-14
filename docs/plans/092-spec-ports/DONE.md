# 092-spec-ports: Port entries in spec and profile

Status: implemented

## Summary
`spec.ParsePort`, `Port`, `RelayPort`, `Input.Ports`/`CLIPorts`, `Spec.Ports`, the duplicate host-port rule in `Build` and `Check` (one `parsePorts` helper), `profile.Profile.Ports` (decoded only), and the commented-out `ports` block in the starter template. Nothing opens a port yet.

## Changes
- internal/spec: new ports.go, ports_test.go; types.go, build.go, check.go (`Check(mounts, ports, allow, envKeys, home)`), check_test.go, devnodes_test.go
- internal/profile: profile.go, profile_test.go, starter_template_test.go
- internal/hostrun/session.go: `checkText` passes `p.Ports`
- templates/starter.yaml.tmpl: commented-out `ports` block after `env:`

## Tests run
- gofmt, `go vet ./...` (plain, integration, e2e tags): clean
- `go test ./...`: pass
- `go test -tags integration ./internal/...`: pass
- `go test -tags e2e ./e2e`: see report
- govulncheck not run (needs network).

## Changelog note
none (ports are checked on save but not yet opened; documented in a later feature).

## Deviations from the plan
- The architecture's duplicate example names `"127.0.0.1:3000"`, which is not a valid entry; the message uses the entries as written (the format is identical).
- The template block sits after `env:`'s last item with a short comment; no blank line.

## Follow-ups
- 096 documents the port messages in the README (tests pin the texts as literals here).
