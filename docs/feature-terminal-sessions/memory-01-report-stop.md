# 01-report-stop: memory

## Done
- Message msgStopped (control), Listener.Stopped/Stops, Sandbox.SendStopped.
- Init waits with Wait4 and WUNTRACED if stdin is a terminal.
- Tests and all test commands pass. Ready for review.

## Next
Review, then merge.

## Decisions and open questions
- Stopped() merges reports into one token; Stops() counts them. A flood of stops cannot block the read loop.

## Parked ideas
None.
