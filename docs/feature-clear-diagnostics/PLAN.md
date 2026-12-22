# Clear diagnostics

## Why
Three messages of masen are incomplete or hard to read.
The error for an unreadable `overlay` file does not name the profile of the mount.
The summary can show `PWD` as unset, but the program always gets it.
A launch error can use more than one line if the program name contains a newline.
After this feature, the user can trust each of these messages and find the cause.

## Design

**Name of the profile**
- A mount error that masen finds when it prepares the bubblewrap arguments uses the same prefix as the other mount errors: `masen: profile tools: mount /home/you/notes: open /home/you/notes: permission denied`.
- `spec` keeps the only function that adds the prefix, and `bwrap` calls it.
- The messages for the top level and `--mount` do not change.

**`PWD`**
- masen sets `PWD` to the working directory, in the same list as `HOME` and `MASEN`. Thus the summary always shows `PWD`, without a source.
- masen refuses `PWD` in `env` with the existing error: `env name "PWD" is set by masen itself and can't be listed in the project file`.
- This is a breaking change. The error also stops a run if only an unused profile lists `PWD`. The user removes the name with `masen --edit`.

**Launch errors**
- The escape function moves from `summary` to a new package, `internal/escape`, as `escape.String`. All packages use it, and `connect` loses its own copy.
- The sandbox init escapes the program name and the full system error, which can repeat the path.
- Messages for usual program names do not change. The exit codes stay 127 and 126.

## Out of scope
- A check in `--inspect` that masen can read an `overlay` file. The run reports the error.
- Other variables that a shell sets, for example `SHLVL` and `OLDPWD`. masen and bubblewrap do not set them.
- A new text for launch errors, for example without the repeated program name.

## Tasks

Each task also passes the lint, unit, integration and end-to-end commands.

### 01-overlay-profile-name
- **Status:** to do
- **Goal:** The error for an `overlay` file that masen cannot open names the profile.
- **Touches:** internal/spec/build.go, internal/bwrap/, e2e/profiles_test.go, manual/mounts.md
- **Depends on:** none
- **Architecture:** Components, Test commands
- **Done when:** tests check the exact message for a profile, the top level and `--mount`, and the cause stays available to `errors.Is`. The manual shows the profile message.

### 02-pwd-set-by-masen
- **Status:** to do
- **Goal:** The summary shows `PWD`, and masen refuses it in `env`.
- **Touches:** internal/spec/, e2e/inspect_test.go, manual/mounts.md, manual/profiles.md
- **Depends on:** 01-overlay-profile-name
- **Architecture:** Components, Test commands
- **Done when:** the summary shows `PWD` one time, and the program gets the working directory, with and without a host value. `env: [PWD]` gives exit code 125 at the top level and in an unused profile. Both manual lists of the variables that masen sets contain `PWD`.

### 03-escape-package
- **Status:** to do
- **Goal:** One package escapes text for the terminal, and all callers use it.
- **Touches:** internal/escape/, internal/summary/, internal/hostrun/, internal/menu/, internal/connect/
- **Depends on:** none in this plan. The architect first permits `internal/escape` in the dependency rule.
- **Architecture:** Components, Decisions, Test commands
- **Done when:** no other escape function is left, and the escape tests are in the new package. The only changed output is in `connect`: it shows printable non-ASCII text as it is and doubles a backslash.

### 04-one-line-launch-errors
- **Status:** to do
- **Goal:** A launch error stays on one line for each program name.
- **Touches:** internal/sandboxinit/, e2e/entrypoint_test.go
- **Depends on:** 03-escape-package
- **Architecture:** Components, Test commands
- **Done when:** a name with a newline gives one line and exit code 127. A script with a newline in its path and a missing interpreter gives one line and exit code 126. The message for a usual missing program is the same as before.
