# Review fixes 4

## Why
A fourth review found six small problems. The entrypoint menu fails on a terminal that reports zero rows. A run with redirected stdin waits too long and prints an extra carriage return. After this feature, these runs work, path checks agree with Linux, and a missing mount names its profile.

## Design
- **Menu height:** zero rows means that the height is unknown, as zero columns means that the width is unknown. masen then does no height check.
- **Relay without terminal input:** `Stop` waits only for the output to drain, for a maximum of 100 ms. Late terminal replies stay in the queue for the next reader. With terminal input, the wait and the flush stay.
- **Newlines:** if stdin is not a terminal, `Start` clears `ONLCR` on the new slave only. The host terminal converts the newline. The host settings do not change.
- **Search permission:** before `.` or `..`, `resolve` does an `Lstat` of the resolved directory with the suffix `/.`. Linux then checks the search permission. An empty component (a double or trailing slash) needs no check. The check also applies to `.` and `..` in the target of a link.
- **Missing profile mount:** the error starts with `profile NAME:` and ends with `Check the path or update the profile with masen --edit`. If the path ends in `/`, it ends with `Create the directory or update the profile with masen --edit`.
- **Session directory:** the Claude session path in the starter and in the recipe gets a final `/`. So its error tells the user to create the directory.
- **Origin of the error:** the name comes from the spelling. If two sources write the same path, the error names the first source. Top-level and `--mount` messages do not change.

## Out of scope
- The profile name in other mount errors, for example "is not a directory".
- A time limit in a test for the shorter wait.

## Tasks

### 01-menu-height
- **Status:** to do
- **Goal:** Show the menu when the terminal reports zero rows.
- **Touches:** internal/menu/ (menu.go, menu_test.go)
- **Depends on:** none
- **Architecture:** Components (`menu`), Test commands
- **Done when:**
  - `TestHeightBoundary` has a case for zero rows. Down and Enter select the second entry, and the terminal settings return to their original values.
  - Heights 4 and 5 give the same results as before. The comments give the rule for an unknown width and an unknown height.

### 02-output-only-relay
- **Status:** to do
- **Goal:** Remove the extra wait and the extra carriage return if stdin is not a terminal.
- **Touches:** internal/term/ (relay.go, term_integration_test.go)
- **Depends on:** none
- **Architecture:** Components (`term`), Decisions (pseudo-terminal relay), Test commands
- **Done when:**
  - `TestRelayOutputOnlyStopKeepsQueuedInput` writes a line to the relay and reads exactly `LINE42\r\n` on the host terminal. Then it queues the input, and the input stays after `Stop`.
  - The settings of the host terminal do not change. `Start` closes the pair if it cannot change the slave.
  - The interactive flush test passes without a change. The developer reports the measured wait; no test has a strict time limit.
  - The comments of `Stop` and `settleTime` agree with the new wait. The comment of the `host` field is `terminal for window size`.

### 03-search-permission
- **Status:** to do
- **Goal:** Refuse a path that uses `.` or `..` after a directory that the user cannot search.
- **Touches:** internal/spec/ (symlink.go, fs_test.go, mountpath_test.go), e2e/mount_paths_test.go, manual/mounts.md
- **Depends on:** none
- **Architecture:** Components (`spec`), Rules, Test commands
- **Done when:**
  - With `sub` at mode `0600`, `../sub/../notes` and `../sub/.` exit 125 in preview and launch. `../notes` and `../sub/` work. With mode `0700`, all four work.
  - The refusal tests skip if the account can search the directory.
  - `rootFS.Lstat` in the unit tests keeps the suffix `/.`. Now it cleans the path, so a unit test cannot see the refusal.
  - The comment of `resolve` tells why it uses `/.`. "Paths with `..`" in the manual gives the rule.
  - The comment about test names in `mount_paths_test.go` is gone.

### 04-profile-in-mount-error
- **Status:** to do
- **Goal:** Name the profile of a missing mount, and remove the unused `expand` helper.
- **Touches:** internal/spec/ (build.go, paths.go, build_test.go), e2e/profiles_test.go, e2e/import_test.go, internal/hostrun/starter_template_test.go, templates/starter.yaml.tmpl, manual/mounts.md, manual/exit-codes.md, manual/recipes.md
- **Depends on:** 03-search-permission
- **Architecture:** Components (`spec`), Rules, Test commands
- **Done when:**
  - A missing path in the second profile of a `use` list exits 125 in preview and launch, and the error names that profile. The test uses a temporary path, not a desktop socket.
  - Tests cover both endings for a profile. The top-level and `--mount` messages stay the same.
  - Both manual pages quote the new message, and tests check the quotes.
  - The Claude session path ends in `/` in the starter and in `manual/recipes.md`. The two starter tests expect the `/`. The end-to-end import test checks `Create the directory` and `profile claude` for a missing session directory.
  - `expand` is gone. A table test of `resolveMounts` has the cases of `TestExpand`. For `~/x/../y` it checks `Spellings[0].Abs` (`/home/u/x/../y`) and `Dest` (`/home/u/y`).
  - Each row of `TestReplacedDefaults` has an explicit destination.

### 05-background-test
- **Status:** to do
- **Goal:** Make the background job test independent of the home directory of the caller.
- **Touches:** e2e/process_test.go, e2e/harness_test.go
- **Depends on:** none
- **Architecture:** Test commands
- **Done when:**
  - The helper uses `newEnv` and gives masen only `HOME`, `PATH` and `NO_COLOR`. The process group, the terminal output and the wait logic stay.
  - `TestProcBackgroundJobFinishes` passes if the `.config` directory of the caller is group-writable.
  - `testMain` runs the helper without a second build. The comment there tells why.
