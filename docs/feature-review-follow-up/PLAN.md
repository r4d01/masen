# Review follow-up

## Why
A review found hints and errors that send the user to the wrong next step. It also found documentation tests that accept an invalid example. After this feature, each hint keeps the options of the user and each error gives its cause. The tests use the checks of a run.

## Design
- **Preview hint:** without `--mount` and `--port`, the current line stays. With one of them, the line is `To preview an entrypoint with the same options, add --entrypoint hello to your command`. As now, `NAME` replaces the name when there are several entrypoints. masen does not repeat the options, so it quotes no paths for a shell.
- **Truncated list:** the line is always `To see all names, run masen --inspect or masen --edit`. It needs no check of whether `--inspect` can succeed.
- **Import source:** a missing path keeps its message. Every other `os.Stat` error stops the import with its cause, before the suffix check.
- **Wording:** each `masen --import <file or URL>` and `masen --import TEMPLATE` in a message becomes `masen --import SOURCE`. The help and the manual tell what `SOURCE` can be.
- **Line numbers:** one helper adds `line N: ` to an error, and adds nothing when the line is unknown. The `use` check and both variable checks use it. masen does not search in YAML merges for the line.
- **Documentation tests:** all tests that read the templates or the YAML examples move to `internal/hostrun` and use `prepareProject`. Tests of the YAML decoding stay in `internal/project`.

- **Starter:** it no longer has the GitHub CLI. The recipe in `manual/recipes.md` is complete without the starter, so it stays.

## Out of scope
- The `CHANGELOG.md` text, also the old `gh-status` entry in *Unreleased*: the planner changes it when the feature finishes.
- The GitHub CLI in the starter line of `docs/ARCHITECTURE.md`: the architect removes it after 05-starter-without-gh.

## Tasks

### 01-preview-hints
- **Status:** to do
- **Goal:** Keep the temporary grants in the preview hint, and give a second way to see all names.
- **Touches:** internal/summary/, internal/hostrun/hostrun.go, internal/hostrun/hostrun_test.go, e2e/inspect_test.go, manual/usage.md, manual/entrypoints.md
- **Depends on:** none
- **Architecture:** Components (`hostrun`, `summary`), Rules, Test commands
- **Done when:**
  - Tests cover the hint with no option, with `--mount` (also a path with spaces) and with `--port`, for one and for several entrypoints.
  - The truncated list names both commands. The manual quotes both new lines, and tests check the quotes.

### 02-import-errors
- **Status:** to do
- **Goal:** Report why masen cannot read an import source, and use `SOURCE` in each message.
- **Touches:** internal/hostrun/ (import.go, edit.go, hostrun.go, flags.go and tests), internal/summary/, e2e/edit_test.go, e2e/noproject_test.go, manual/import-edit.md, manual/entrypoints.md, manual/usage.md
- **Depends on:** 01-preview-hints
- **Architecture:** Components (`hostrun`, `source`), Rules, Test commands
- **Done when:**
  - A source below a directory without search permission exits 125 with the path and `permission denied`. The editor does not start and no project file appears. The "unreadable path" case of `TestImportSourceRefusals` expects this error.
  - The messages for a missing path, a URL and a file that is not a template stay the same.
  - No message or manual page has `<file or URL>` or `--import TEMPLATE`. `manual/usage.md` says that `SOURCE` is a template file, an HTTPS URL or a directory with a project file.

### 03-yaml-lines
- **Status:** to do
- **Goal:** Never print `line 0`, correct the mount alias test and describe the real check order.
- **Touches:** internal/project/variables.go, internal/project/profiles.go, internal/project/variables_test.go, internal/project/project_test.go, manual/profiles.md
- **Depends on:** none
- **Architecture:** Components (`project`), Decisions (one preparation step), Test commands
- **Done when:**
  - With a top-level merge, a bad `use` name, a bad variable in a mount and one in a command give errors without a line. Without a merge, each keeps its exact line.
  - The alias test uses `mounts: {a: &r ro, b: *r}` and checks `the mode of "b" must be a plain string`. A separate test shows that a profile can use an alias for its whole `mounts` mapping. The comment agrees with both.
  - `manual/profiles.md` says that masen first reads the YAML, checks the `use` names, expands the variables and checks the mount modes. Then it checks the top level, each profile and each entrypoint.

### 04-documentation-tests
- **Status:** to do
- **Goal:** Check the templates and the documentation examples with the production checks.
- **Touches:** internal/project/ (manual_examples_test.go, starter_template_test.go, minimal_template_test.go), new test files in internal/hostrun/, e2e/import_test.go
- **Depends on:** 02-import-errors, 05-starter-without-gh
- **Architecture:** Components (templates, `README.md`), Rules, Test commands
- **Done when:**
  - An unused profile with `env: [HOME]` fails the shared test helper. An unused profile with a missing `ro` path passes.
  - `prepareEntrypoint` and `parseAndCheck` are gone from `internal/project`, and no helper has a second copy. Each current assertion about the templates and the manual stays.
  - `TestImportStarter` does not call `needOverlay`. It compares complete host names from the network section, and only `claude` shows `api.anthropic.com`.

### 05-starter-without-gh
- **Status:** to do
- **Goal:** Remove the GitHub CLI from the starter template, and from the tests and manual pages that describe the starter.
- **Touches:** templates/starter.yaml.tmpl, internal/project/starter_template_test.go, e2e/import_test.go, manual/recipes.md, manual/threat-model.md
- **Depends on:** 03-yaml-lines
- **Architecture:** Components (templates), Rules, Test commands
- **Done when:**
  - The starter has only the profiles `claude`, `vscode` and `git`, and the entrypoints `claude` and `vscode`. No comment names the GitHub CLI, and `api.github.com` is gone. The `git` profile keeps `~/.gitconfig` and `github.com`, and both entrypoints still use it.
  - The starter tests expect these two entrypoints. The credential test and `TestImportStarter` still show that each entrypoint gets its own login or socket and not that of the other. `TestImportStarter` no longer creates `.config/gh`.
  - In `manual/recipes.md`, the starter section has no GitHub CLI text, and its example of a fixed command uses `claude`. The "GitHub CLI" recipe keeps its grants, its risk text and "Not verified".
  - `manual/threat-model.md` has no item for the GitHub CLI part of the starter.
