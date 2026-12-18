# 01-input: memory

## Done
Poll loop with wake pipe, buffered keys, 50 ms Esc wait, tests. Awaiting review.
## Next
Merge after user OK.
## Decisions and open questions
run takes *os.File in/wake; a wake byte returns ErrCancelled for now (03-signals changes it to Interrupted).
## Parked ideas
none
