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
