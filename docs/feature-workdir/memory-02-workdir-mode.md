# 02-workdir-mode: memory

## Done
- parseWorkdir and splitPathMode in flags.go; cliMounts in hostrun.go adds the working directory as a CLI mount entry.
- e2e and unit tests, manual/usage.md, manual/mounts.md, --help.

## Next
Review by the user, then merge.

## Decisions and open questions
- The entry uses the physical path, so all mount rules apply with the source "command line".

## Parked ideas
none
