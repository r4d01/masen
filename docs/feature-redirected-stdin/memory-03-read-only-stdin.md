# 03-read-only-stdin: memory

## Done
Relay opens a write-only writer for a read-only stdin terminal; drops output on failure. Tests and manual done. Waiting for review.
## Next
Merge after the user agrees.
## Decisions and open questions
Seam: package var openWriter in relay.go.
## Parked ideas
None.
