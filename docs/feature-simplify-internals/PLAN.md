# Simplify internals

## Why
Three functions use more types, maps and loops than they need, so they are difficult to read and to change.
Simpler code is easier to audit. The behavior of masen does not change.

## Design
- **No change that a user can see:** options, error texts and their order, hints, help, variables, origins and mounts stay the same. So there is no changelog line.
- **`parseFlags`:** local variables replace the four flag types. One helper, `valueFlag`, registers the options that take a value. It gives the same error for an empty value and an omitted value. `--edit` uses `FlagSet.BoolFunc`. It is the first command only if its value is true.
- **`buildEnv`:** one function reads the host environment into a map, and the last assignment of a name wins. Then `buildEnv` adds masen's variables, the listed names with their origins, and the other safe names. One `seen` set prevents duplicates. The signature of `buildEnv` stays, so the current tests need no change. `Build` uses the same map function for `HOME`, and `lookupEnv` goes.
- **`Build`:** a map holds the index of each configured mount by destination. The index is valid only before the sort.
- **Tests first:** each task adds its missing test in a separate commit. The test must pass on the old code and on the new code.
- **Comparison:** before the merge, the developer compares the old and the new function on many inputs with a temporary test. This test is not committed. The result goes into the report to the user.

## Out of scope
- `session.save`: the change saves two lines but adds a state variable.
- A shared `within` helper: a copy of five lines is simpler than a new package.
- The special case for entrypoints without profiles.
- Changes of behavior, messages or speed.

## Tasks

### 01-parse-flags
- **Status:** to do
- **Goal:** `parseFlags` handles all options in one place, without its own flag types.
- **Touches:** `internal/hostrun/flags.go`, `internal/hostrun/flags_test.go`
- **Depends on:** none
- **Architecture:** Rules, Test commands
- **Done when:**
  - A new test checks the full error text of `--edit=x`. It passes on the old code and on the new code.
  - The current tests pass without changes.
  - `entrypointFlag`, `commandFlags`, `editFlag`, `importFlag` and `missingValue` are gone.
  - The old and the new function give the same options, error texts, hints and help detection for all lists of up to four arguments. The arguments include each option with a value, with an empty value and without a value, wrong values, `-h`, an unknown option, `--` and a program.
  - Lint, unit, integration and end-to-end tests pass.

### 02-spec-lookups
- **Status:** to do
- **Goal:** `buildEnv` and `Build` find variables and mounts with one map each.
- **Touches:** `internal/spec/env.go`, `internal/spec/build.go`, `internal/spec/build_test.go`
- **Depends on:** none
- **Architecture:** Components (`internal/spec`), Rules, Test commands
- **Done when:**
  - A new test has several configured mounts, and two of them replace defaults. At least one of these is not the first mount. Only these two have the mark `Replaced`, and only a hidden default gives `Hidden`. The test passes on the old code and on the new code.
  - The current tests pass without changes.
  - `lookupEnv` and the second search in `Build` are gone.
  - The old and the new `buildEnv` give the same values, origins, order and missing names for at least 100,000 random cases. The cases include duplicate and empty assignments, text without `=`, `LC_*`, names that masen sets, and names from several sources.
  - Lint, unit, integration and end-to-end tests pass.
