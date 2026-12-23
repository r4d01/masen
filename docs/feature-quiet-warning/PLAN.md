# Quiet warning

## Why
The warning before each run is in capital letters and names "the agent", but masen runs all types of programs.
The README repeats this warning and mentions agents in its first sentence. A calm text for each program is easier to read.

## Design
- **Warning before each run:** "Do not mount sensitive data that the program must not read. Do not mount directories with links to such data." The meaning, the position and the bold red color on a terminal do not change.
- **README, first paragraph:** "masen runs untrusted programs, for example scripts and build tools, in a [bubblewrap](https://github.com/containers/bubblewrap) sandbox on Linux. The network proxy allows no hosts by default."
- **README, second paragraph,** in place of the block in capital letters: the warning word for word, then "You decide what to mount: masen does not refuse a mount because of its content."
- **Quotes:** the README and the example in `manual/usage.md` quote the warning. The comment of the constant names both, and a test compares them with the constant.
- **`CHANGELOG.md`,** at the finish: "The warning before each run is now in normal letters and applies to each program. Before, it was in capital letters and named an agent. Its meaning did not change."

## Out of scope
- The word "agent" in the vision, the manual and internal comments.
- The product name Claude Code in the README line about recipes.
- The color of the warning.

## Tasks

### 01-warning-text
- **Status:** to do
- **Goal:** The warning and the README have the calm texts from *Design*.
- **Touches:** `internal/summary/warning.go`, `internal/summary/summary_test.go`, `README.md`, `manual/usage.md` (*The summary*)
- **Depends on:** none
- **Architecture:** Components (`internal/summary`, `README.md`), Rules, Test commands
- **Done when:**
  - `masen true` prints the new warning first. The current color test passes without changes.
  - A test fails if the README or `manual/usage.md` does not contain the constant word for word.
  - The old warning is in no file, apart from `docs/` and `CHANGELOG.md`.
  - The README does not contain the word "agent" and has a maximum of 450 words.
  - Lint, unit, integration and end-to-end tests pass.
