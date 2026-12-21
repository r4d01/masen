# 01-check-profiles: memory

## Done
- prepareProject checks top level, each profile alone, each entrypoint. Profile errors get `profile NAME: `.
- project decode error for a profile mode uses the same prefix.
- Tests, manual pages, package comment done. All test commands pass.

## Next
- Wait for the user review, then merge.

## Decisions and open questions
- An error inside one profile that names its own source shows the name twice: `profile spare: mount "/a" (profile spare, ro) and ...`. Fix needs a change in spec (outside Touches).

## Parked ideas
