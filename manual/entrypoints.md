# Entrypoints

An entrypoint is a named command in your folder's profile. Instead of typing the command each time, you run it by name or pick it from a menu.

## Defining entrypoints

Entrypoints are a list in the profile (`masen --edit` opens it):

```yaml
entrypoints:
  - name: hello
    command: [echo, hello]
    description: Print a greeting
  - name: claude
    command: [env, DISABLE_AUTOUPDATER=1, claude]
    description: Claude Code without its updater
```

- `name` (required): letters, digits, `.`, `_` and `-`; unique in the list.
- `command` (required): a non-empty list of strings. The first one, the program, is not empty and no string contains a NUL character; later arguments may be empty. The command runs without a shell, like `masen PROGRAM ARGS...`: `$(...)`, `~` and globs are not expanded.
- `description` (optional): a string.

**Risk.** There is no `env:` map for a command. To set a fixed variable, put it in the command, as in `env DISABLE_AUTOUPDATER=1 claude`. The profile file then holds that value as plain text, and the summary does not print it, but anyone who can read the profile can. Keep secrets out of commands. Pass a secret through the `env` section of the profile, which holds names only.

**Risk.** Every entrypoint of a folder shares every mount, every `env` grant and every allowed host of that folder's profile. Naming a command `build` does not limit what it can reach.

A wrong entry is a profile error that names its line, for example `line 4: entrypoint name "a" is listed twice`. It is checked on every run and when `--edit` or `--import` saves.

## Running one

```sh
cd ~/src/myproject
masen --entrypoint hello
```

`masen --inspect` shows the names of all entrypoints. See [usage.md](usage.md).

`--entrypoint NAME` takes no program and no `--edit` or `--import`, and can be given once. `--mount` and `--port` combine with it. As with every option, it goes before anything else: after a program, `--entrypoint` belongs to that program (`masen ls --entrypoint x` runs `ls`).

The summary has a line `Entrypoint: NAME` after the profile line. It shows the name only, never the command's arguments.

Without a program, masen picks the entrypoint before the warning and the summary:

- plain `masen` runs the only entrypoint directly;
- with two or more, it shows a menu;
- with none, it is an error (below).

## The menu

The menu shows one row per entrypoint: `[x]` marks the current row, `[ ]` the others, followed by the first line of the description with control characters escaped. Below the rows is this footer:

```
↑/↓ move · Enter run · Esc cancel · masen --edit changes the list
```

Up and Down move, Enter runs, Esc or Ctrl-C cancels with `masen: no entrypoint chosen` (exit code 125). Masen cuts a row to the screen width minus one column; a character outside ASCII counts as two columns. Masen cuts the description first. If the footer is too wide, masen shows this shorter footer:

```
↑/↓  Enter run  Esc cancel
```

Masen clears the menu before the summary.

Masen never shows a cut name, because two cut names can look the same. When a complete name does not fit the screen width, or when the rows and the footer are taller than the screen, masen does not show the menu. It exits with code 125 and lists up to 10 names:

```
masen: the entrypoint menu does not fit the terminal; use --entrypoint NAME or give a program
Entrypoints: run01, run02, run03, run04, run05, run06, run07, run08, run09, run10, and 14 more
To see all names, run masen --inspect
```

Run one of the names with `masen --entrypoint NAME`, or make the terminal larger.

`SIGINT`, `SIGTERM`, `SIGHUP` or `SIGQUIT` sent to masen while the menu is shown clear it, restore the terminal and end masen by that signal. If a launcher ignored the signal, masen cannot end by it and the exit code is 128 plus the signal number. `SIGQUIT` always gives exit code 131.

The menu needs stdin and stderr to be terminals. Otherwise:

```
masen: choosing an entrypoint needs a terminal; use --entrypoint NAME or give a program; entrypoints: a, b, c
```

## Errors

All of these exit with 125. Lists of names show at most 10, then `and N more`.

| Situation | Message |
|---|---|
| `--entrypoint NAME`, no profile | `masen: --entrypoint NAME needs a profile, and there is none for this folder; create one with masen --import <file or URL>` |
| `--entrypoint NAME`, no entrypoints | `masen: --entrypoint NAME: the profile has no entrypoints; add them with masen --edit` |
| unknown name | `masen: no entrypoint "NAME" in the profile; entrypoints: a, b, c` |
| `--entrypoint` and a program | `masen: --entrypoint takes no program` |
| `--entrypoint` and `--edit` or `--import` | `masen: --edit takes no other option` (or `--import`) |
| `--entrypoint` twice | `masen: --entrypoint can be given only once` |
| no name | `masen: --entrypoint needs a name` |
| plain `masen`, profile without entrypoints | `masen: no program and no entrypoint in the profile. Try masen --edit to add entrypoints, or masen --help` |
| plain `masen`, no profile | `masen: no program or profile here. Try masen --mount .:ro ls, masen --import TEMPLATE, or masen --help` |

Usage errors print one line with a correction and no help text. See [usage.md](usage.md).
