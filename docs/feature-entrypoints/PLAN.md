# Entrypoints

## Why
Starting a program in the sandbox often needs a long command with fixed variables and flags (VS Code on Wayland, Claude without its updater). Entrypoints keep these commands in the host-side profile. Plain `masen` then starts one of them from a menu, or directly when there is only one, and `masen --entrypoint NAME` picks one by name. `masen PROGRAM [ARGS...]` works as before.

## Design
- **Profile:** optional `entrypoints:` list. Each entry has `name` (required, unique, letters, digits, `.`, `_`, `-`), `command` (required, non-empty list of strings, run without a shell exactly like `masen PROGRAM ARGS...`) and `description` (optional). Errors are profile errors (125) with the line number, checked at run time and on `--edit`/`--import` save. No `env:` map on entrypoints: fixed variables go into the command (`[env, DISABLE_AUTOUPDATER=1, claude]`), so the profile still holds no values.
- **Choosing (host side, before the warning and summary):** a program runs as today. `--entrypoint NAME` runs that entrypoint (unknown name: 125, `masen: no entrypoint "NAME" in the profile`); it takes no program (`masen: --entrypoint takes no program`), no `--edit` or `--import`, and only once, all usage errors (125). After the program, `--entrypoint` belongs to the program. Plain `masen`: one entrypoint runs directly, two or more show the menu, none is the usage error pointing to `masen --edit` (or `--import` without a profile). `--mount` and `--port` combine with all of these.
- **Menu:** needs stdin and stderr to be terminals (otherwise 125, `masen: choosing an entrypoint needs a terminal; use --entrypoint NAME or give a program`). One row per entrypoint, `[x]` on the current row and `[ ]` on the others, then the first line of its description, control characters escaped. Below the rows: ``run `masen --edit` to edit the entrypoints.`` Up/Down moves, Enter runs, Esc or Ctrl-C cancels with 125. The menu is cleared before the summary.
- **Messages:** the new error texts go into the README and are checked by tests.

## Out of scope
- An `env:` map on entrypoints, and shell features in `command` (`$(...)`, `~`, globs); the README's `GTK_THEME="$(gsettings ...)"` variant stays a hand-typed command.
- Extra arguments for an entrypoint (`masen --entrypoint claude --resume`).
- Showing the chosen entrypoint in the summary.
- A default entrypoint, menu search, or remembering the last choice (masen writes no state).

## Tasks

### 01-profile
- **Status:** done
- **Goal:** The `entrypoints:` list in the profile, checked (name rules, unique names, non-empty `command`, line numbers) at run time and on `--edit`/`--import` save.
- **Touches:** internal/profile/, README.md (Profiles)
- **Depends on:** none
- **Architecture:** Components, Tech stack, Test commands
- **Done when:** unit tests cover a valid list and each error; the README describes the fields.

### 02-menu
- **Status:** done
- **Goal:** New package `internal/menu` that draws the rows, reads Up/Down/Enter/Esc/Ctrl-C in raw mode, clears itself and returns the choice or "cancelled". New component: the architect adds it to Components.
- **Touches:** internal/menu/
- **Depends on:** none
- **Architecture:** Components, Tech stack, Decisions, Test commands
- **Done when:** unit tests drive it with scripted keys and check the drawing, first-line descriptions and escaped control characters.

### 03-choose
- **Status:** to do
- **Goal:** The `--entrypoint` flag and the choosing rules in hostrun, with the error texts.
- **Touches:** internal/hostrun/, README.md (Usage, Exit codes, the menu)
- **Depends on:** 01-profile, 02-menu
- **Architecture:** Overview, Components, Test commands
- **Done when:** unit tests cover every rule and error; e2e runs an entrypoint through `--entrypoint` and through plain `masen` with a single entrypoint; the README quotes every new message.

### 04-starter
- **Status:** to do
- **Goal:** `claude` and `vscode` entrypoints in the starter template and the README examples, in place of the "Start it with" lines.
- **Touches:** templates/, README.md (examples)
- **Depends on:** 03-choose
- **Architecture:** Components, Test commands
- **Done when:** the template-equals-README test passes and both entrypoints decode.
