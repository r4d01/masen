# 01-mount-paths: memory

## Done
- spec keeps each spelling (Path, Abs, Origin) in ResolvedMount.Spellings; Build checks each one.
- resolve follows the OS for "..", "." and empty components (not-a-directory error).
- Manual quotes both messages; tests check the quotes.

## Next
- Wait for review, then merge.

## Decisions and open questions
- A spelling with ".." also resolves the clean destination; a different, missing or not-directory clean target gives the "changes target" error.

## Parked ideas
none
