# Docs clarity

## Why
The manual says that a program cannot change files while its job is stopped. This is not true for processes in other process groups.
The README has 1,355 words and repeats the manual, so a new user needs too much time to start.

## Design
- **Ctrl-Z:** the behavior does not change. masen stops and resumes the process group of the program, as a shell does without masen. This applies to stdin with and without a terminal.
- **New text in `manual/exit-codes.md`,** directly below the heading *Ctrl-Z, `fg` and `bg`*:
  > Ctrl-Z stops the process group of the program, as without masen. A process in a different process group can continue to change files while the shell shows the job as stopped. For example, `timeout` uses a different process group, but `timeout --foreground` does not.
- **README:** a short quick start. The draft in `docs/FEEDBACK.md` at `f06c909` is the base, with these changes:
  - "You decide what to mount: masen does not refuse a mount because of its content." comes after the warning.
  - `--inspect` "shows the access and does not start a program".
  - masen opens `$VISUAL`, else `$EDITOR`, else `vi`.
  - The section *What works today* replaces the section *Manual*. It has one line for each feature, with a link to its manual page. It also links to the recipes.
  - The name has one line: it comes from Bill Masen in *The Day of the Triffids*. The quote and the story go.
- **Facts that move to the manual:** the check of `PATH` and the line for the startup file go to `manual/install.md`. The sentence about the decision what to mount goes to `manual/threat-model.md`.
- **`CHANGELOG.md`,** at the finish: the item about Ctrl-Z with a pipe, a file or `/dev/null` gets this last sentence: "As without masen, a process in a different process group can continue."
- **`docs/FEEDBACK.md`:** stays in the repository. After both tasks are merged and before the finish, the coordinator of the session updates it to the short form: a table with the result of each suggestion, and a `git show` command for the full review.

## Out of scope
- A stop of processes in other process groups.
- Changes to the code, apart from one comment.
- The simplifications in `docs/IDEAS.md`.
- Other corrections of the manual pages.

## Tasks

### 01-ctrl-z-scope
- **Status:** to do
- **Goal:** The manual and the comment say exactly which processes Ctrl-Z stops and `fg` resumes.
- **Touches:** `manual/exit-codes.md` (*Ctrl-Z, `fg` and `bg`*), `internal/hostrun/suspend.go` (only the comment of `suspendRedirected`)
- **Depends on:** none
- **Architecture:** Rules, Test commands
- **Done when:**
  - The manual has the new text from *Design*.
  - The items about `fg` and `bg` and the sentence "masen stops the program first and then itself" name the process group of the program.
  - The manual and the comment do not say that no file can change while the job is stopped.
  - A manual check with `timeout` and `timeout --foreground` agrees with the text, for stdin with and without a terminal.
  - Lint and the unit tests pass. The diff changes no code.

### 02-short-readme
- **Status:** to do
- **Goal:** The README is a short quick start, and no necessary fact is lost.
- **Touches:** `README.md`, `manual/install.md`, `manual/threat-model.md`
- **Depends on:** none
- **Architecture:** Components (`README.md`), Rules, Test commands
- **Done when:**
  - The README has a maximum of 450 words and follows *Design*.
  - The warning is equal to the constant in `internal/summary/warning.go`. The template is equal to `templates/minimal.yaml.tmpl`.
  - `manual/install.md` and `manual/threat-model.md` have the moved facts.
  - Each command in the README works in a new directory with a new build. Each link opens an existing file.
  - The unit tests pass.
