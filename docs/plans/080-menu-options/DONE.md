# 080-menu-options: menu.Options

Status: implemented

## Summary
`menu.Run(in, out, opts menu.Options)` with the fields Mode, Title, Rows, Color and Signals. Drawing, keys and results are unchanged.

## Changes
internal/menu/menu.go, internal/menu/menu_integration_test.go, internal/hostrun/session.go (`editEnv.menu`), internal/hostrun/init.go (two calls, named fields), internal/hostrun/edit_integration_test.go (fake). init_integration_test.go has no menu fake.

## Tests run
gofmt, three vets, unit, integration (`-count=20` for internal/menu and internal/hostrun), e2e, govulncheck: all pass.

## Changelog note
none

## Deviations from the plan
None. The edit fixture's `menuFn` keeps its own signature; only the fake reads fields from `opts`.

## Follow-ups
none
