# masen feedback

There are no open issues.

The last review was on 2026-12-23, for `main` at `b947a4f`. It found three issues, and all are resolved in the feature `redirected-stdin`. To read the full review, run `git show 0762e53:docs/FEEDBACK.md`.

| Issue | Result |
| --- | --- |
| 1. The program can still change files while Bash reports a stopped job | Done. With redirected stdin, Ctrl-Z stops the program and then masen. `fg` and `bg` resume the run |
| 2. A read-only input terminal loses prompts and can block the program | Done. masen opens the terminal again for writing. If it cannot, it drops the output and the run continues |
| 3. A stopped noninteractive program cannot receive a resume request | Done. With redirected stdin, masen forwards `SIGCONT` to the program group |

The review also suggested five optional simplifications. None is implemented.

| Simplification | Result |
| --- | --- |
| A. Keep option handling in one place | Recorded in [IDEAS.md](IDEAS.md) |
| B. Reuse grants for entrypoints without profiles | Rejected. It adds a special case to save approximately 1.4 ms with 20 entrypoints |
| C. Build the environment in priority order | Recorded in [IDEAS.md](IDEAS.md) |
| D. Index mounts by destination | Recorded in [IDEAS.md](IDEAS.md) |
| E. Validate saved text in one place | Recorded in [IDEAS.md](IDEAS.md) |
