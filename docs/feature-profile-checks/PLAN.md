# Profile checks

## Why
masen finds an invalid value in a profile only when an entrypoint uses the profile. So a save can succeed, and a later small change then shows an old error. masen now checks each profile alone on every save and load, and the error names the profile. The feature also makes the related code simpler.

## Design
- **Order:** after the file is decoded, `prepareProject` prepares the top level, each profile alone and each entrypoint, in this order. The first error stops a run, `--inspect` or the check after a save, also for `masen PROGRAM`. The decode still finds an invalid mount mode or variable before these checks.
- **Same checks for each profile:** it uses `prepareSources` with the profile as the only source. So the value rules stay in `spec`, and the config directory check (for example `~/.config: rw`) also applies. No rule gets a second copy.
- **Error form:** `profile spare: <error>`, without quotes. The error of an invalid mount mode gets the same form. Messages that quote a name inside a sentence stay, for example `uses profile "gti"`.
- **Profile before entrypoint:** an invalid value in a used profile now also names the profile, not the entrypoint.
- **Env names:** the text after the prefix stays: `profile spare: env name "HOME" is set by masen itself and can't be listed in the project file`.
- **Conflicts:** two sources that conflict are an error only of the entrypoint that combines them: `entrypoint build: ...`. Two entries of one profile that give the same path different modes are an error of that profile, also if it is unused.
- **Missing host files:** masen still checks if paths exist only for the selected run or preview.
- **Lookup by name:** the loop over the profiles fills a map from name to source. The entrypoints use it in the order of their `use` list.

## Out of scope
- Reuse of the prepared top level for entrypoints without profiles: it adds a special case and a shared value, and saves only a few checks.

## Tasks

### 01-check-profiles
- **Status:** to do
- **Goal:** Check each profile alone on save and load, and name the profile in each error.
- **Touches:** internal/hostrun/checks.go, internal/hostrun/hostrun_test.go, internal/hostrun/edit_integration_test.go, internal/hostrun/import_integration_test.go, internal/project/project.go, internal/project/profiles_test.go, e2e/profiles_test.go, manual/profiles.md, manual/import-edit.md
- **Depends on:** none
- **Architecture:** Components (`project`, `spec`), Rules, Decisions (one preparation step), Test commands
- **Done when:**
  - Tests use an unused profile with `env: [HOME]`, `ports: ["::3000"]`, `allow: ["bad host"]`, `/proc: ro`, `~/.config: rw`, an invalid mode, and one path with two modes. Each error starts with `profile spare: `, after the project file path.
  - A used profile gives the same error. For one invalid value, a save, `--inspect` and `masen PROGRAM` give the same error, and only the save adds `; saved`.
  - A test with several errors shows the order: top level, profile, entrypoint.
  - Two valid profiles that conflict pass when they are used apart. They fail with `entrypoint NAME: ` when one entrypoint uses both.
  - An unused profile with a missing path does not stop a run.
  - An import with `.: ro` at the top level and `.: rw` in a used profile exits 125, ends in `; saved` and keeps the text. The next run names both sources.
  - `TestSaveRefusesConflictInEntrypoint` is now `TestRunRefusesEntrypointConflict`.
  - `manual/profiles.md` and `manual/import-edit.md` name each profile in the checks. `manual/profiles.md` quotes one profile error, and a test checks the quote.
  - The package comment of `project` starts with `Package project locates, checks`.

### 02-simplify-loading
- **Status:** to do
- **Goal:** Remove repeated work and copies in the code that loads and imports a project file. The behavior does not change.
- **Touches:** internal/project/load.go, internal/project/profiles.go, internal/project/variables.go, internal/project/project_test.go, internal/project/variables_test.go, internal/hostrun/hostrun.go, internal/hostrun/session.go, internal/hostrun/import.go, internal/hostrun/import_integration_test.go
- **Depends on:** 01-check-profiles
- **Architecture:** Components (`hostrun`, `project`), Rules, Test commands
- **Done when:**
  - `Parse` makes the YAML tree for line numbers one time, after the strict decode, and handles its error. `checkUse` and `expandProject` take the tree, not the text.
  - Tests cover an empty file, a file with only comments, aliases, a bad `use` name and a variable error. Messages, line numbers and error order stay the same.
  - `Host.Variables` is exported and `hostVariables` is gone.
  - One function with one `os.Stat` replaces `isDir` and `missingDir`. Tests cover a directory, a missing path, a URL, a template and a local file that is not a template, with the current messages.

### 03-env-and-starter
- **Status:** to do
- **Goal:** Remove an error that cannot occur, correct a test name, and test that the starter entrypoints keep their credentials apart.
- **Touches:** internal/spec/env.go, internal/spec/build.go, internal/spec/env_test.go, cmd/masen/main_test.go, e2e/import_test.go
- **Depends on:** none
- **Architecture:** Components (`spec`, templates), Test commands
- **Done when:**
  - `buildEnv` returns only `vars` and `unset`, and `Build` has no error check for it. The tests of `buildEnv` keep their cases.
  - `TestRunStubsReturn125` is now `TestRunWithoutRequiredArgumentsReturns125`.
  - The end-to-end test of the starter inspects each entrypoint. It checks that `claude`, `vscode` and `gh-status` each show their own login or socket, and not those of the other two.
