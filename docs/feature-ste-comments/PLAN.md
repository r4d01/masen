# Comments in Simplified Technical English

## Why
CLAUDE.md requires ASD-STE100 for code comments, but the existing comments came before that rule. About 1,250 comment lines in `cmd`, `internal` and `e2e` must use it, so that the reader gets one clear style.

## Design
- Change comments only. Code, test logic, strings, error messages, `README.md` and `manual/` do not change.
- Keep the meaning. If a comment is wrong or stale, correct it to agree with the code. Do not change the code.
- A comment states the rule itself. It does not refer to `docs/VISION.md`, `docs/ARCHITECTURE.md`, `docs/IDEAS.md` or `docs/feature-*/`.
- Keep Go conventions: a doc comment starts with the name of the identifier, and `//go:build` lines do not change.
- **Checklist** for each comment:
  - Use approved STE words with their approved meaning. Technical names and verbs (`mount`, `sandbox`, `profile`, `bind`, `expand`) are permitted.
  - Use one word for one meaning in the package (for example, always "folder", not "folder" and "directory").
  - A descriptive sentence has a maximum of 25 words. An instruction has a maximum of 20 words and uses the imperative.
  - Use the active voice and the simple tenses (past, present, future). Do not use "-ing" forms as verbs.
  - Use articles where possible. A noun cluster has a maximum of three words.
  - One topic in each paragraph, with a maximum of six sentences.
- **Check that only comments changed:** with comments removed, the Go tokens of each changed file are the same as on `main`. For example, compare the output of a short `go/scanner` script in the scratchpad that prints all tokens except `COMMENT`.

## Out of scope
- Comments in the `Makefile` and `.github/`.
- Changes to code, messages or the manual. If a comment shows a real bug, do not change the code: list the bug in your final report.

## Tasks

### 01-hostrun
- **Status:** to do
- **Goal:** Rewrite the comments in `internal/hostrun` (about 220 lines).
- **Touches:** internal/hostrun/
- **Depends on:** none
- **Architecture:** Rules, Test commands
- **Done when:** Every comment follows the checklist. The comment-only check passes. Lint, unit, integration and e2e tests pass.

### 02-spec
- **Status:** to do
- **Goal:** Rewrite the comments in `internal/spec`, `internal/bwrap` and `internal/summary` (about 280 lines).
- **Touches:** internal/spec/, internal/bwrap/, internal/summary/
- **Depends on:** none
- **Architecture:** Rules, Test commands
- **Done when:** Same as 01-hostrun, for these packages.

### 03-profile
- **Status:** to do
- **Goal:** Rewrite the comments in `internal/profile`, `internal/source` and `internal/menu` (about 250 lines).
- **Touches:** internal/profile/, internal/source/, internal/menu/
- **Depends on:** none
- **Architecture:** Rules, Test commands
- **Done when:** Same as 01-hostrun, for these packages.

### 04-e2e
- **Status:** to do
- **Goal:** Rewrite the comments in `e2e` and `cmd/masen` (about 175 lines).
- **Touches:** e2e/, cmd/masen/
- **Depends on:** none
- **Architecture:** Rules, Test commands
- **Done when:** Same as 01-hostrun, for these packages.

### 05-runtime
- **Status:** to do
- **Goal:** Rewrite the comments in `internal/control`, `sandboxinit`, `term`, `proxy`, `forward`, `connect` and `pipe` (about 330 lines).
- **Touches:** internal/control/, internal/sandboxinit/, internal/term/, internal/proxy/, internal/forward/, internal/connect/, internal/pipe/
- **Depends on:** none
- **Architecture:** Rules, Test commands
- **Done when:** Same as 01-hostrun, for these packages. The integration tests of the concurrent packages also pass with `-count=20`.

### 06-templates
- **Status:** to do
- **Goal:** Rewrite the comments in `templates/*.yaml.tmpl`.
- **Touches:** templates/
- **Depends on:** none
- **Architecture:** Components (templates), Test commands
- **Done when:** Every comment follows the checklist. Only comment lines change, and each template decodes to the same values. The template tests and all other tests pass.
