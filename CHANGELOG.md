# Changelog

## Unreleased

- If the entrypoint menu cannot show a full name, masen does not show the menu.
  It lists up to ten names and tells you to use `masen --inspect` to see all
  of them. If only the footer does not fit, the menu uses a shorter footer.
- `masen --help` starts with two examples for a folder without a profile. A
  usage error now prints one short line with a correction, not the full help.
- If the path for `--import` does not exist, the message names all the
  sources that `--import` accepts: a template file, a URL or a folder.
- `--inspect` shows each port one time, in the "Ports:" section of the summary.
- Manual fixes: the ports example no longer uses the same host port two
  times, `--edit` and `--import` have one table of outcomes, and the recipes
  use `${masen.*}` variables in place of fixed paths.
- The comments in the starter and minimal templates now use simpler English.
  The templates grant the same access as before.
- Profiles keep their `${masen.*}` variables. masen expands them each time it
  loads the profile, only in mount paths and entrypoint commands. A profile
  copied to a different folder gets the paths of that folder. A folder path
  with `#`, `:` or a quote is now permitted.
- `--import` copies the source text and does not expand it. It replaces an
  existing `# masen profile for` first line and does not add a second one.
- `masen --import FOLDER` copies the profile of a different folder. If that
  folder has no masen profile, masen refuses it.
- `masen --inspect` shows the summary, all entrypoint names and the planned
  ports. It does not show a menu, open a port or start a program. It accepts
  `--mount` and `--port`.
- The summary now ends with one line: the mode of the project folder, its
  path, the profile status and the selected entrypoint.
- If `--edit` or `--import` cannot write the profile, your text is no longer
  lost: masen keeps the draft and prints its path.
- In the entrypoint menu, a signal that the launcher ignored no longer makes
  masen hang; it exits with 128 plus the signal number.
- Save and run now show the same first error, with the profile path. A YAML
  error shows only the first issue, for example `line 1: unknown profile field "bogus"`.
  With piped answers, the error starts on its own line after the prompt.
- A missing directory in a mount hint now says `create the directory` instead
  of an unquoted `mkdir -p` command.
- The README is now a short quick start: install, a first run, a minimal
  template (`templates/minimal.yaml.tmpl`) and an entrypoint. Everything else
  moved to a user manual in `manual/`, one page per topic, with the risk of each
  example that grants access written next to it.
- First release: run any program in a bubblewrap sandbox with per-folder
  profiles (`--import`, `--edit`), mounts with modes `hide`/`ro`/`overlay`/`rw`/`dev`,
  an allowlist-only network proxy and exposed ports (`--port`). See the README and `manual/`.
- VS Code can run in the sandbox on a Wayland desktop, with Claude Code inside it;
  the starter template has a VS Code part instead of Codex, and templates can use
  `${masen.UserID}` and `${masen.WaylandDisplay}`.
- The starter template's start commands turn off Claude Code's updater inside the
  sandbox, and a link clicked inside no longer starts a browser there.
- Entrypoints: a profile can list commands under `entrypoints:`. Plain `masen`
  runs the only one, or shows a menu to pick one (Up/Down, Enter, Esc cancels).
  `masen --entrypoint NAME` runs one by name. The starter template comes with
  `claude` and `vscode` entrypoints.
- The entrypoint menu always gives the terminal back, also when masen gets
  SIGTERM or SIGHUP (masen then ends by that signal), and arrow keys work on slow
  connections. Its footer names the keys, long names are cut to the screen width,
  and a list taller than the screen is refused with a hint to use `--entrypoint`.
- `--import` and `--edit` check a profile exactly as a run does: a profile they
  save without an error is accepted by the next run. Text that fails a check is
  still saved, so nothing you typed is lost; masen prints the first error and
  exits 125, and the run refuses it until `masen --edit` fixes it. The `edit
  again?` question is gone. Text over 1 MiB is not saved, and your copy is kept.
- If the config folder can't be synced after `--import` or `--edit` saved a
  profile, masen says that the profile is saved but may not survive a crash,
  instead of reporting a plain failure.
- Mounts like `x` and `/path/to/project/x`, and `rw` mounts that overlap masen's
  config folder, are now reported when saving, not only at the next run.
  `--import` refuses a project inside masen's config folder before reading the
  template.
- Allow entries such as `a..b` or `a:080` are refused consistently.
- `--mount` works like Docker's `-v`: the value is split at the last
  colon, and an unknown mode such as `.env:rww` is an error that lists the modes.
  A path containing a colon needs an explicit mode, for example `/data/a:b:ro`.
- Entrypoint commands with an empty program or a NUL character, and malformed
  ports such as `::3000` or `[[::1]:8080:3000`, are refused when saving and at
  `--port`; port errors list the three valid forms.
- Clearer errors: `--entrypoint` tells a missing profile, an empty list and an
  unknown name apart and lists up to 10 names; a missing mount suggests
  `masen --edit` or fixing `--mount`, and `mkdir -p` only for paths ending in `/`.
  The summary names the chosen entrypoint. Every masen error starts with `masen:`.
