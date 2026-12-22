# 03-separate-terminals: memory

## Done
- relay.go: hostPTY type, one for each host terminal (TIOCGDEV). All tests and docs written; ready for review.
## Next
- Reviewer merges.
## Decisions and open questions
- TIOCGDEV failure: Start returns an error (a wrong guess would break line ends or order).
## Parked ideas
- None.
