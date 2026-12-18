# VS Code follow-up: quieter starter, no `claude: ide`

## Why
With the starter template, Claude Code in the sandbox keeps saying "auto update failed", because its updater can't replace the read-only program. A link clicked inside the sandbox, for example in VS Code's terminal, starts a browser inside the sandbox with an empty profile. Both are noise the user then has to read past or close. And now that VS Code runs inside the sandbox, the `claude: ide` link to a VS Code window on the host is no longer needed: it goes, together with its route around the proxy.

## Design
**Starter template and README examples:**
- **No updater inside:** the start commands set `DISABLE_AUTOUPDATER=1`. Use `masen env DISABLE_AUTOUPDATER=1 claude`, and for VS Code put it after `VSCODE_CLI=1`; Claude Code in VS Code's terminal inherits it. The setting goes in the command, not the profile, because a profile's `env` holds only names whose values come from the host, and on the host Claude Code should keep updating. Remote Control keeps working. The comment "Claude's updater fails inside the sandbox; that is expected" and the README sentence like it are replaced.
- **No browser inside:** `/usr/bin/xdg-open: hide` in the VS Code part of the starter. A clicked link then fails ("Permission denied") instead of starting a browser with an empty profile. A host without `/usr/bin/xdg-open` refuses the missing path, so delete the line there.
- `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC` stays as it is.

**Removing `claude: ide`:** everything goes, with no note that it existed.
- **Setting and host side:** the `claude:` section of profiles (it then fails as an unknown field, like any other); the lock-file search and the link (`internal/ide`); the `~/.claude/ide` mount, its "writable" and port-clash refusals and their README errors; the `IDE:` summary line; and the README's "VS Code link" section with its threat-model entry. The starter's commented `claude: ide` block becomes one comment: Claude Code in VS Code's terminal reaches the extension over the sandbox's own loopback.
- **Channel and sandbox init:** the VS Code message kind in `internal/control`, and `__init`'s `--ide-port` with its listener.
- **After this:** the proxy and exposed ports are the only routes out of the sandbox.
- **Owners first:** the product-manager removes the `claude: ide` exception from `docs/VISION.md`, and the architect removes the VS Code link from `docs/ARCHITECTURE.md` (overview roles, `internal/ide` component), before 02 starts.

## Out of scope
- Other starter changes (`CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC` stays); setting values in a profile's `env`.
- Opening clicked links in the host's browser.

## Tasks

### 01-starter-quiet
- **Status:** to do
- **Goal:** `DISABLE_AUTOUPDATER=1` in the start commands and `/usr/bin/xdg-open: hide`, as in Design.
- **Touches:** templates/starter.yaml.tmpl, internal/profile/ (starter test), README.md
- **Depends on:** none
- **Architecture:** Components, Test commands
- **Done when:** the starter test keeps the template equal to the README and imports it, and all Test commands pass.

### 02-remove-ide-setting
- **Status:** to do
- **Goal:** remove the setting, `internal/ide`, the lock-folder mount and refusals, the summary line, bubblewrap's `--ide-port`, and the README and starter parts, as in Design.
- **Touches:** internal/ide/ (deleted), internal/profile/, internal/spec/, internal/bwrap/, internal/summary/, internal/hostrun/, e2e/, templates/starter.yaml.tmpl, README.md
- **Depends on:** 01-starter-quiet, and the owners' changes to `docs/VISION.md` and `docs/ARCHITECTURE.md`
- **Architecture:** Components, Test commands
- **Done when:** a profile with `claude:` fails as an unknown field (tested); no code, test, template or README text names `claude: ide`, `~/.claude/ide` or the link; all Test commands pass.

### 03-remove-ide-channel
- **Status:** to do
- **Goal:** remove the VS Code message kind in `internal/control`, and `__init`'s `--ide-port` and listener.
- **Touches:** internal/control/, internal/sandboxinit/, internal/hostrun/ (the listener call)
- **Depends on:** 02-remove-ide-setting
- **Architecture:** Components, Test commands
- **Done when:** no VS Code message or `--ide-port` is left, the control and init tests are updated, and all Test commands pass.
