# 02-menu: memory

## Done
internal/menu: Choose(in, out *os.File, []Item) (int, error), ErrCancelled; tests drive run() with scripted keys.
## Next
Ask user to merge.
## Decisions and open questions
Reuses summary.Escape. Lone Esc = cancel; arrows wrap around.
## Parked ideas
none
