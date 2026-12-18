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
