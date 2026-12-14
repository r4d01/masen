# 083-source: reading an import template

Status: implemented

## Summary
New package `internal/source`: `Check` validates an `--import` source's name (https only, `.yaml.tmpl`), and `Reader.Read` reads a local regular file or fetches an https URL once, within 1 MiB and 30 seconds. Nothing imports it yet.

## Changes
- internal/source/source.go, source_test.go, source_integration_test.go (all new)

## Tests run
- gofmt, go vet (plain, integration, e2e tags): clean
- go test ./...: pass
- go test -tags integration ./internal/source: pass
- govulncheck with go1.27.5: 0 affecting vulnerabilities
- e2e not run (no change outside internal/source)

## Changelog note
none

## Deviations from the plan
None. The 11-redirect case is a separate test (TestReadURLRefusesEleventhRedirect); a self-redirecting loop covers the limit too.

## Follow-ups
None.
