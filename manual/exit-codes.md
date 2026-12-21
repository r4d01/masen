# Exit codes and errors

## Codes

| Code | Meaning |
|---|---|
| the program's own | The program ran and exited. |
| 128+N | The program was killed by signal N. |
| 126 | The program was found but cannot be executed. |
| 127 | The program was not found on the sandbox's `PATH`. |
| 125 | masen's own error: usage error, no entrypoint chosen, bad or unsafe profile, missing path, refused mount, unsafe current folder, replaceable executable, missing `bwrap`, or the sandbox could not be set up (bubblewrap's error output is shown). Also every `--edit` and `--import` outcome except a save or no changes, including a refusal. |

`masen --help` prints the usage to stdout and exits 0.

`masen --edit` exits 0 after a save and when there are no changes, and 125 for everything else. `masen --import` exits 0 after a save and when you decline to keep an unchanged template, and 125 for everything else. See [import-edit.md](import-edit.md).

## 125 is not proof of a masen failure

A program can exit 125 and can print a line that starts with `masen:`. The prefix helps a person read stderr. A script cannot use either the prefix or the exit code to identify the source of the failure with certainty.

All of masen's own output (warning, summary, refusals, errors) goes to stderr, so the program's stdout stays clean.

## Signals

In a run, `SIGINT`, `SIGTERM`, `SIGHUP` and `SIGQUIT` sent to masen are forwarded to the program. In the entrypoint menu they end masen by that signal. If a launcher ignored the signal, masen cannot end by it and the exit code is 128 plus the signal number. `SIGQUIT` always gives exit code 131. `--edit` and `--import` handle them as described in [import-edit.md](import-edit.md).

## Terminal sessions

When any of stdin, stdout or stderr is a terminal, masen allocates a new pseudo-terminal and gives the program its slave side as its controlling terminal; the program runs as its foreground process group. So `/dev/tty`, password prompts and job control work. The host terminal itself never enters the sandbox, so `TIOCSTI` input injection reaches only the sandbox's own terminal. Window size changes are copied. When the program exits, masen waits briefly, discards pending input (answers to escape-sequence queries and anything typed ahead, so none reaches your shell) and restores the terminal. Pipes and files are passed through unchanged.

## Reserved names

`__init` and `__connect` are masen's internal roles inside the sandbox, so a program literally named `__init` or `__connect` cannot be started directly.

## Folders masen refuses to start in

The home folder and every folder above it, `/`, `/usr`, `/etc`, `/proc`, `/dev`, `/sys`, `/run` and `/tmp` itself. Work in a project folder below your home. The check uses the physical path, symlinks resolved. The exit code is 125.

## Where to find an error

- Entrypoint and usage errors: [entrypoints.md](entrypoints.md).
- Errors of `--import` and `--edit`, including the profile checks on save: [import-edit.md](import-edit.md).
- `--import` and `--edit` also take no other option: with `--mount`, `--port`, a program or each other it is a usage error (125) that names the first one, for example `masen: --import takes no other option`. `--import` without a value, or with an empty one, is `masen: --import needs a template file, a URL or a folder`.
- A `--mount` value whose last part is not a mode: `masen: --mount "/data/a:b": "b" is not a mount mode (use hide, ro, overlay, rw or dev); a path containing a colon needs an explicit mode, for example PATH:ro`.
- A configured path that does not exist: `masen: mount "~/x": /home/you/x does not exist; create it, or fix the entry with masen --edit` for a profile entry, or `...; create it, or fix or drop this --mount` for `--mount`. A path written with a trailing `/` ends in `; create the directory, or fix ...` instead of `create it`; files and sockets never get that text. Example:

```
masen: mount "missing files/": /home/you/project/missing files does not exist; create the directory, or fix or drop this --mount
```
