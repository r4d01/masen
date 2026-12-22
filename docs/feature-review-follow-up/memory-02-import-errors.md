# 02-import-errors: memory

## Done
Import stops on an os.Stat error that is not "missing". SOURCE wording in messages, help, manual. Tests pass.
## Next
Wait for review and merge.
## Decisions and open questions
The error text is the os.Stat error: `stat PATH: permission denied`.
## Parked ideas
none
