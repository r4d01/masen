# 03-value-rules: memory

## Done
spec.ParseAllow is the union-strict rule (host edges, no empty label, no port leading zeros, zone message); spec.CheckEnvName exported; profile calls spec.ParseMode/ParseAllow/CheckEnvName. README mode message updated. All tests pass.
## Next
Wait for user approval, then merge.
## Decisions and open questions
Profile errors for allow/env are spec's messages unwrapped; mode error is `mounts: "<path>": unknown mount mode ...`.
## Parked ideas
none
