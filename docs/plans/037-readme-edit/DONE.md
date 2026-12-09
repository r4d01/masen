# 037-readme-edit: README documents `masen --edit`

Status: implemented

## Summary
The README now documents `masen --edit` (new subsection "Editing profiles"), limits every "never creates" claim to runs, points profile creation to `--edit`, and brings the symlink paragraph up to 032's resolver, with an example message in 032's form.

## Changes
- README.md: Usage (synopsis, options row, none-defaults sentence), new "Editing profiles", agent examples (one sentence each), Exit codes, Profiles, Default view (line 243 fix), Symlinks paragraph, Threat model.
- docs/plans/037-readme-edit/DONE.md.

## Tests run
- Lint: `test -z "$(gofmt -l .)" && go vet ./... && go vet -tags integration ./... && go vet -tags e2e ./...`: no output, no errors.
- Binary built from main (4ef679e) with `go build -trimpath` outside the checkout, run with a temporary private HOME and TMPDIR: `EDITOR=true` (no changes, new and existing profile), `EDITOR=false`, missing editor (`$EDITOR=hx`, default `vi`), blank `VISUAL`, a saving script (template lines, `saved`, modes 700/700/600), an invalid-text script (declined, and `y` then `n`), a conflict script, `--edit` with `--dry-run`/`--mount`/a program, an unwritable TMPDIR, SIGTERM during the edit, `--edit` in home and in `/`, a symlinked profile, a planted symlink chain, a direct planted link, and 46 chained links. All README messages were copied from these runs.

## Changelog note
The README documents `masen --edit`, which creates and edits profiles in your editor, and explains that links met while resolving a mount path are checked too.

## Deviations from the plan
None. The mount path in the symlink example is the expanded absolute path (`/home/you/trusted-alias`), as the real binary prints it, even when `~/...` is given.

## Follow-ups
- Not run against the real binary: Ctrl-C and Ctrl-\ going to the editor, and the abort by signal at the `edit again?` prompt. Those statements come from the plan (035's behaviour); 036 or the Planner may want to confirm them.
