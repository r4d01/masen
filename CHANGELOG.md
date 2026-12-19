# Changelog

## Unreleased

- First release: run any program in a bubblewrap sandbox with per-folder
  profiles (`--import`, `--edit`), mounts with modes `hide`/`ro`/`overlay`/`rw`/`dev`,
  an allowlist-only network proxy and exposed ports (`--port`). See the README.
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
- Mounts like `x` and `/path/to/project/x`, and `rw` mounts that overlap masen's
  config folder, are now reported when saving, not only at the next run.
  `--import` refuses a project inside masen's config folder before reading the
  template.
- Allow entries such as `a..b` or `a:080` are refused consistently.
