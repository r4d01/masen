# masen feedback

There are no open issues.

The last review was on 2026-12-22, for `main` at `c2f31d5`. It found five issues, and all are resolved. To read the full review, run `git show 275a312:docs/FEEDBACK.md`.

| Issue | Result | Feature |
| --- | --- | --- |
| 1. Ctrl-Z leaves the terminal session stuck | Done. Ctrl-Z returns control to the shell, and `fg` resumes the program | `terminal-sessions` |
| 2. File overlay errors omit the profile name | Done | `clear-diagnostics` |
| 3. The terminal relay sends stderr to stdout | Done. Each terminal gets its own output | `terminal-sessions` |
| 4. The environment summary can show `PWD` as unset | Done. masen sets `PWD` and refuses it in `env` | `clear-diagnostics` |
| 5. A program name can split a launch error across lines | Done | `clear-diagnostics` |
