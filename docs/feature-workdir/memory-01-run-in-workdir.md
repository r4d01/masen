# 01-run-in-workdir: memory

## Done
- `--workdir PATH` (flags.go, hostrun.go), `project.ResolvePath` (shared with `dirProject`), `spec.Input.Start` for relative `--mount` paths.
- Fix text "work in a directory ..." in both messages, quote and tests.
- Tests: e2e/workdir_test.go, internal/hostrun/workdir_test.go. Manual: usage.md, mounts.md.

## Next
- User review, then merge.

## Decisions and open questions
- `--workdir` with `--edit` or `--import` stays the generic "takes no other option" error until task 04.
- `--workdir` is a plain path now; the mode comes in task 02.

## Parked ideas
