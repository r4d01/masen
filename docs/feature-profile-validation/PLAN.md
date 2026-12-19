# Profile validation

## Why
Today an import can save a profile that the next run refuses: `x: ro` next to the absolute path of the same `x` set to `rw`, or a project inside masen's own config folder. Allow entries, environment names and mount modes are also checked by two parsers that disagree (`a..b` passes `profile` but fails `spec`, `a:080` fails `profile` but passes `spec`). This feature makes `spec` the only owner of these rules and lets save and run share its checks. Save keeps the typed text even when it fails, but reports the same first error the next run would; a profile that saves without an error is accepted by the next run unless the host changed.

## Design
- **Pin today's behaviour first.** A table test lists the allow, port, mount-mode and env values accepted and refused today: bracketed IPv6, zones, leading zeros, host punctuation, empty modes, reserved env names. Both parsers run on a profile today, so a value is refused if either refuses it. That combined result stays: a profile that loads today still loads.
- **`spec` owns the value rules.** It exports the rule for each mode, allow entry and env name. `profile` keeps YAML shape, order, duplicates and line numbers and calls `spec` per value; its own regexes and `validAllow` go. `profile` imports `spec`, never the reverse.
- **One mount check for save and run.** One `spec` function expands mounts against home and the project folder, refuses forbidden paths and finds duplicates, naming each entry's origin. `Build` runs it on profile and `--mount` entries; save runs it on the profile with the project's physical folder. Relative and absolute entries are compared, so `x` and `/proj/x` are duplicates at save.
- **Profile-folder overlap.** The project folder and the `rw` entries are checked against the profile folder whenever save and run check a profile, so save reports it like any other error. `--import` still refuses a project inside the config folder, or an existing profile, before reading the template; no file is written.
- **Save flow.** `--edit` and `--import` save the text as it is; if it fails a check, masen prints the first error and exits 125 (no `edit again?` prompt). Text over 1 MiB is not saved: masen prints the size error and the path of the kept private copy, exit 125. `--edit` opens any profile that passes the file checks (owner, mode, links, size), whatever its content. A run with a broken profile prints only the first error, no hint line, exit 125. The proxy keeps its own request matching. Changed messages are updated in the README and its tests in the same task.

## Out of scope
- Port and entrypoint input errors (brackets, empty commands, `--entrypoint` messages): feature input-errors.
- Sharing the checked read between load, edit and save; `Original.mode`: feature profile-save.
- Dead code (`AllowList.Match`, `EnvVar.From`), `flags.go`, `checks.go` cleanup: feature simplify.
- Checks that need the host's files (existence, symlinks, device types, writable sources, executables): they stay at run time.
- Moving error messages to `manual/` pages: feature user-docs.

## Tasks

### 01-baseline
- **Status:** to do
- **Goal:** a table test pinning which allow, port, mode and env values `profile.Parse` plus `spec.Check` accept and refuse today.
- **Touches:** internal/profile/validation_test.go (new)
- **Depends on:** none
- **Architecture:** Components, Test commands
- **Done when:** it passes on today's code unchanged and covers bracketed IPv6, zones, leading zeros, host punctuation, `a..b`, `a:080`, empty modes and reserved env names.

### 02-save-flow
- **Status:** to do
- **Goal:** `--edit`/`--import` save text as it is; a failed check prints the first error, exit 125, no `edit again?` prompt. Over 1 MiB: not saved, size error and kept copy's path, exit 125. `--edit` opens any profile passing the file checks; a run with a broken profile prints only the first error, no hint line, exit 125.
- **Touches:** internal/hostrun/{session,edit,import,hostrun}.go, internal/profile/edit.go, tests, README.md
- **Depends on:** none
- **Architecture:** Decisions (editor on a private copy; failing text saved as is), Test commands
- **Done when:** an invalid edit is saved and exits 125 with the error; over 1 MiB leaves the profile unchanged and names the copy; `--edit` opens a profile with invalid YAML; no `edit again?` prompt remains; README quotes match.

### 03-value-rules
- **Status:** to do
- **Goal:** `spec` exports the mode, allow and env-name rules; `profile` calls them and drops its own regexes and `validAllow`.
- **Touches:** internal/spec/{allow,env,types}.go, internal/profile/profile.go, tests, README.md
- **Depends on:** 01-baseline, 02-save-flow
- **Architecture:** Decisions (`spec` is the shared core), Components, Test commands
- **Done when:** the 01 table passes unchanged; `profile` has no value parser of its own; `spec` imports no masen package.

### 04-shared-checks
- **Status:** to do
- **Goal:** one `spec` function expands, refuses and de-duplicates mounts (with origins) against home and the project folder; save and run use it and the profile-folder overlap check alike. `--import` refuses a project inside the config folder before reading the template.
- **Touches:** internal/spec/{check,paths}.go, internal/spec/build.go (step 1), internal/hostrun/session.go, internal/profile/overlap.go, tests, README.md
- **Depends on:** 03-value-rules
- **Architecture:** Decisions (`spec` is the shared core; failing text saved as is), Components, Test commands
- **Done when:** importing `x: ro` with `/proj/x: rw` saves, prints the duplicate error, exits 125, and the next run prints the same error; an overlapping `rw` entry behaves the same; import from inside the config folder writes no file and reads no template; a `--mount` conflict still names both origins; `check_test.go` has no relative/absolute exception.

### 05-build-grouping
- **Status:** to do
- **Goal:** `Build` keeps each resolved mount with its file info and links instead of four index-aligned slices.
- **Touches:** internal/spec/build.go, internal/spec/build_test.go
- **Depends on:** 04-shared-checks
- **Architecture:** Components, Test commands
- **Done when:** unit, integration and e2e tests pass unchanged; error order, replacement rules, self-binds and parent-first ordering are the same.
