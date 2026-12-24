# Working directory option

## Why
masen works only in the current directory. The user wants to start it from a different directory, for example from the home directory:
`masen --workdir /tmp/playground:ro --mount mydata:ro`. This gives the program `/tmp/playground` as working directory and `~/mydata` read-only.

## Design
- **Two directories:** the *start directory* is where the user types the command. The *working directory* is the `--workdir` directory, or the start directory without this option. Both are physical paths.
- **Start directory:** relative `--workdir`, `--mount` and `--import` paths start here. The checks on the working directory do not apply to it, and the program does not see it without a mount.
- **Working directory:** it selects the project file, its relative paths, `${masen.WorkingDirectory}` and the entrypoints. All current checks on the working directory apply to it.
- **No `chdir`:** the masen process stays in the start directory. `bwrap` already gets the working directory with `--chdir`.
- **Path of `--workdir`:** masen resolves it as the system does, a link before `..`. `dirProject` uses the same function. The shell expands `~`, not masen. masen never creates the directory.
- **Mode:** `--workdir PATH[:MODE]` with `ro`, `overlay` or `rw`. One helper splits this value and the `--mount` value at the last colon.
- **The mode is a mount entry:** masen adds the physical working directory with this mode to the `--mount` entries. The current merge, overlay and conflict rules then apply. There is no second code path.
- **No mode:** masen adds no entry. The `.` entry of the project file applies, or the default `rw`. This is different from `--mount`, where no mode means `ro`.
- **A different mode in the project file is an error, not an override:** a command must not change `ro` to `rw` silently. The current message names both sources.
- **`--mount .:ro` stays the main form** in the README, the examples and the hints.
- **Hints:** messages such as `masen --edit` do not repeat `--workdir`. The manual tells the user to add it.

## Out of scope
- A mode with `--edit` or `--import`. There, a directory with a colon in its path needs `cd`.
- New rules for symlinks: a link in the `--workdir` path works as with `cd`.

## Tasks
For each task, all test commands must pass, except the one that runs only in CI.

### 01-run-in-workdir
- **Status:** done
- **Goal:** `masen --workdir PATH` runs and inspects in PATH, and relative `--mount` paths start at the start directory.
- **Touches:** `internal/hostrun/` (`flags.go`, `hostrun.go`, `checks.go`, `import.go`), `internal/project/` (`location.go`, `overlap.go`), `internal/spec/` (`types.go`, `build.go`), `e2e/`, `manual/usage.md`, `manual/mounts.md`, `manual/import-edit.md`
- **Depends on:** none
- **Architecture:** Overview, Components, Rules, Test commands
- **Done when:**
  - An end-to-end test starts in the home directory. The program starts in the `--workdir` directory, reads `mydata`, cannot write to it and cannot see other files of the home directory.
  - Tests cover a relative path, a link, `link/..`, the project file with a relative mount, and a refused directory such as the home directory.
  - A missing directory, a file, an empty value and a second `--workdir` each give an error with exit code 125. The manual quotes the errors. masen creates nothing.
  - "Fix: run masen from a directory ..." becomes "Fix: work in a directory ..." in both messages, their quote and their tests.
  - With `--workdir`, the hint of `--inspect` tells the user to add `--entrypoint NAME` to the same command.
  - `--help` and `manual/usage.md` describe the option.

### 02-workdir-mode
- **Status:** done
- **Goal:** `--workdir PATH:MODE` sets the mode of the working directory for one run or `--inspect`.
- **Touches:** `internal/hostrun/` (`flags.go`, `hostrun.go`), `e2e/`, `manual/usage.md`, `manual/mounts.md`
- **Depends on:** 01-run-in-workdir
- **Architecture:** Components (`internal/spec`), Rules, Test commands
- **Done when:**
  - End-to-end tests show that `ro` refuses a write, `overlay` discards it and `rw` keeps it. The last summary line shows the mode.
  - Without a mode, a `.: ro` entry of the project file still applies.
  - A different mode in the top level, a profile or `--mount` is an error that names both sources. The same mode merges.
  - `hide`, `dev`, an unknown mode and an empty mode give an error that names `ro`, `overlay` and `rw`. A path with a colon works with an explicit mode.
  - The manual states the different defaults of `--workdir` and `--mount`.

### 03-ambiguous-mount
- **Status:** to do
- **Goal:** `.` could mean each of the two directories. If they are different, masen refuses a relative `--mount` path that is the start directory or contains it.
- **Touches:** `internal/spec/` (`build.go`, `paths.go` and tests), `e2e/mount_paths_test.go`, `manual/mounts.md`. Not `internal/hostrun/`, `manual/usage.md` or `e2e/workdir_test.go`: task 04 changes them.
- **Depends on:** 02-workdir-mode
- **Architecture:** Components (`internal/spec`), Rules, Test commands
- **Done when:**
  - `.`, `./`, `..` and `sub/..` are refused in each mode. `mydata`, `../other`, `~` and absolute paths work.
  - `--mount .:ro` works without `--workdir` and with `--workdir .`.
  - The error names the start directory. It suggests `--workdir PATH:MODE` for the working directory and the absolute path for a mount. `manual/mounts.md` quotes it.
  - In `manual/mounts.md`, "The mode of the working directory" is a link to `usage.md#the-mode-of-the-working-directory`.

### 04-edit-import
- **Status:** to do
- **Goal:** `--edit` and `--import` work on the project file of the `--workdir` directory.
- **Touches:** `internal/hostrun/` (`flags.go`, `hostrun.go`, `edit.go`, `import.go` and tests), `e2e/` (`edit_test.go`, `import_test.go`, `inspect_test.go`, `workdir_test.go`), `manual/usage.md`, `manual/import-edit.md`, `manual/entrypoints.md`, `manual/exit-codes.md`
- **Depends on:** 02-workdir-mode
- **Architecture:** Overview, Rules, Test commands
- **Done when:**
  - From the home directory, `--workdir PATH --edit` and `--workdir PATH --import SOURCE` use the project file of PATH, in each option order.
  - A relative `--import` template and a relative `--import` directory start at the start directory.
  - A mode with `--edit` or `--import` is an error. "takes no other option" becomes "takes no other option except --workdir" in the messages, their quotes and their tests.
  - In `manual/usage.md`, this sentence replaces "`--edit` and `--import` take no `--workdir`.": "If a message tells you to run `masen --edit` or `masen --import`, add the same `--workdir PATH` to that command."
  - If the manual uses the form `masen --workdir PATH --import SOURCE`, `TestManualImportBlocksRunOneImport` also finds it.
