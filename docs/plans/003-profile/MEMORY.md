# 003-profile: memory

## Current step
Implementation and tests done; awaiting user confirmation, then write DONE.md (Status: implemented) and delete this file.
## Done so far
internal/profile: profile.go (types, validation), location.go, refusal.go, load.go, overlap.go, profile_test.go.
## Next steps
User review; DONE.md.
## Decisions made
- Folder checks use Stat (follow symlinks), so a symlinked ~/.config is allowed if its target is safe; CheckOverlap refuses it when it leads into the cwd or an rw mount.
- Overlap uses its own symlink resolver so dangling symlinks are followed too.
- Empty mode normalised to "ro"; profile size limit 1 MiB.
## Open questions
none
## Test status
Lint, Unit, Integration, govulncheck (only unreachable vulns in required modules) pass.
