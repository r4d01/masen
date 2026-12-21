# Review fixes

## Why
An external review found a loss of data: `--edit` and `--import` delete an unreadable draft after a successful edit. It also found that `--inspect` does not say which command it previews, and that some manual text is wrong. This feature corrects these faults. It does not change which project files are valid.

## Design
- **Unreadable draft:** if masen cannot open or read the editing copy, and the copy is a regular file, masen keeps it. The error shows the cause and the escaped path, and ends in `not saved, your text is in <path>`. The exit code is 125.
- **Not a regular file:** masen still refuses a symlink or another nonregular file with `not a regular file`, and removes the editing directory. It never follows a link to recover a draft. `O_NOFOLLOW`, `O_NONBLOCK` and the size limit stay.
- **Preview label:** if the project file has entrypoints, `masen --inspect` prints `Preview for masen PROGRAM (top level only).` before the summary.
- **Next command:** after the entrypoint list, it prints `To preview an entrypoint, run masen --inspect --entrypoint NAME`. If there is only one entrypoint, the line has its real name in place of `NAME`.
- **No change without entrypoints or with a name:** without entrypoints, the output of `--inspect` stays the same. `--inspect --entrypoint NAME` stays identical to the summary of a run, plus its last line.
- **Truncated lists:** `entrypointNames` adds the line `To see all names, run masen --inspect` only when it leaves out names. The menu error no longer has its own copy of that line.
- **Starter template:** the entrypoint `gh` becomes `gh-status` with the command `[gh, auth, status]`. An entrypoint runs a fixed command, so `gh` alone showed only its help. The profile keeps the name `gh`.

## Out of scope
- Checks of unused profiles and the code simplifications: the next feature, see `docs/IDEAS.md`.
- Drafts after an editor failure or a signal: masen still removes them, as the manual says.

## Tasks

### 01-keep-draft
- **Status:** done
- **Goal:** Keep an unreadable regular draft of `--edit` and `--import`, and tell the user where it is.
- **Touches:** internal/hostrun/session.go, internal/hostrun/edit_integration_test.go, internal/hostrun/import_integration_test.go, manual/import-edit.md
- **Depends on:** none
- **Architecture:** Components, Rules, Decisions (editor on a private copy), Test commands
- **Done when:**
  - For both commands, a test editor writes new text and sets mode 000. masen exits 125 and prints the cause and the draft path.
  - The test restores the read permission and finds the full text. The original project file has not changed, and a refused import creates none. The test skips as root.
  - `TestEditCopyReplacedByNonFile` passes without a change.
  - The manual names this case in the exit code table and in the list of cases where the editing directory stays.

### 02-inspect-scope
- **Status:** done
- **Goal:** Say which command `--inspect` previews and how to preview an entrypoint. Tell the user how to see all names when a list is truncated.
- **Touches:** internal/hostrun/hostrun.go, internal/hostrun/flags.go, internal/hostrun/hostrun_test.go, internal/summary/, e2e/inspect_test.go, e2e/profiles_test.go, README.md, manual/usage.md, manual/entrypoints.md
- **Depends on:** none
- **Architecture:** Overview (host side), Components, Rules, Test commands
- **Done when:**
  - Tests cover zero, one and several entrypoints. The case with one entrypoint has a profile with different grants.
  - Named inspection still equals the run summary. Inspection opens no port and starts no program, and shows no command arguments or environment values.
  - With more than 10 entrypoints, the unknown name, no terminal and small terminal errors each show the hint one time. With 10 or fewer, they do not show it.
  - `--help` says that `--inspect` without `--entrypoint` previews `masen PROGRAM`.
  - The README shows `masen --inspect --entrypoint hello` before `masen`, and says that `masen --inspect` lists all entrypoints. The manual quotes the new lines.

### 03-manual-fixes
- **Status:** done
- **Goal:** Correct the wrong text in the manual and the README, and rename the GitHub CLI entrypoint of the starter template.
- **Touches:** README.md, manual/profiles.md, manual/import-edit.md, manual/recipes.md, manual/exit-codes.md, manual/mounts.md, manual/threat-model.md, templates/starter.yaml.tmpl, internal/project/starter_template_test.go, e2e/import_test.go
- **Depends on:** 01-keep-draft, 02-inspect-scope
- **Architecture:** Components (templates, README), Rules, Test commands
- **Done when:**
  - `manual/profiles.md` and `manual/import-edit.md` say that mounts with the same destination and mode merge, also with `--mount`, and that different modes conflict. A repeated YAML key is an error.
  - `manual/profiles.md` describes `use` beside `command` and `description`.
  - `manual/recipes.md` says that `masen true` checks only the top level and that `masen --inspect --entrypoint claude` checks the Claude mounts. It has the path `/etc/profile`.
  - The 125 row of `manual/exit-codes.md` no longer says "except a save or no changes". The link to the editing outcomes stays.
  - The README says to keep the `masen` and `bwrap` executables outside the working directory and all writable mounts. The comment in the clone command stays.
  - The template, the recipe and the tests use `gh-status`. The recipe says that each entrypoint runs a fixed command.
