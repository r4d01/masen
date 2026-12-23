# masen feedback

There are no open issues.

The last review was on 2026-12-23, for `main` at `ba638b4`. It confirmed that the three issues of the review before it are resolved, and it found no other critical bug. It made two suggestions, and both are done in the feature `docs-clarity`. To read the full review, run `git show f06c909:docs/FEEDBACK.md`.

| Suggestion | Result |
| --- | --- |
| Clarify which processes Ctrl-Z stops | Done. The manual says that Ctrl-Z stops the process group of the program, and that a process in a different process group can continue. This also applies to a terminal on stdin, so the text is not only about redirected input |
| Replace the README with a shorter text | Done, with changes to the proposed text. The README has 448 words. It says that you decide what to mount. The check of `PATH` is now in [install.md](../manual/install.md) |

The review before it suggested five optional simplifications. None is implemented.

| Simplification | Result |
| --- | --- |
| A. Keep option handling in one place | Recorded in [IDEAS.md](IDEAS.md) |
| B. Reuse grants for entrypoints without profiles | Rejected. It adds a special case to save approximately 1.4 ms with 20 entrypoints |
| C. Build the environment in priority order | Recorded in [IDEAS.md](IDEAS.md) |
| D. Index mounts by destination | Recorded in [IDEAS.md](IDEAS.md) |
| E. Validate saved text in one place | Recorded in [IDEAS.md](IDEAS.md) |
