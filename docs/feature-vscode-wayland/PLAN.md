# VS Code in the sandbox (Wayland spike)

## Why
With `claude: ide`, VS Code runs outside the sandbox with all of your rights, and the link is a route around the proxy to a port on your computer. This spike runs VS Code itself in masen on a Wayland desktop, with Claude Code's extension and CLI inside it. That way all traffic goes through the allowlist, and the editor sees only the project. The try-out then shows whether this can replace the `claude: ide` link.

## Design
The starter template gains a VS Code part built from existing mounts, `env` and `allow`, plus two new import variables so that it needs no hand-adapted socket path. No separate VS Code template.
- **Wayland:** the starter mounts `/run/user/${masen.UserID}/${masen.WaylandDisplay}: ro` and passes `WAYLAND_DISPLAY` and `XDG_RUNTIME_DIR` through `env`. No X11, D-Bus, audio or portals. GPU optional: `/dev/dri/renderD128: dev`; without it Chromium draws in software.
- **Install:** VS Code from the .deb or .rpm package, under `/usr`, which the sandbox already sees. Snap and Flatpak installs won't work.
- **Start:** the Electron binary directly, not the `code` launcher, which detaches and exits: `masen env VSCODE_CLI=1 /usr/share/code/code --ozone-platform=wayland --password-store=basic .`. `VSCODE_CLI=1` keeps masen's `PATH`: without it VS Code reads its environment from `$SHELL -i -l -c`, where Debian's `/etc/profile` resets `PATH`, and `claude` isn't found in the integrated terminal. `--password-store=basic` because there is no D-Bus and so no OS keyring. Chromium's own sandbox works inside masen; its `/dev/shm` is the sandbox's private one.
- **Data:** the host's own VS Code files at their usual paths, so no folder flags: `~/.config/Code: overlay` (VS Code writes logs and state there; `ro` fails at startup, writes are gone after the run) and `~/.vscode/extensions: ro`. Install extensions, Claude Code's included, on the host. Nothing from the sandbox runs on the host later. Cost: the sandbox can read all of it, including every extension's `globalStorage`.
- **Next to the host's VS Code (required):** the sandboxed one starts while the host's is open; `/run` is private, so neither finds the other's IPC sockets.
- **Claude Code:** the extension and the `claude` CLI talk over the sandbox's own loopback, so the `claude: ide` link isn't needed. Credentials as in the README's Claude Code example.
- **Network:** through the proxy variables masen already sets: `api.anthropic.com`, `platform.claude.com`, `claude.ai`, `marketplace.visualstudio.com`. `update.code.visualstudio.com` is not allowed: VS Code can't update `/usr` from inside.
- **Expected noise:** software rendering without `/dev/dri`, no D-Bus, the update host refused, and host sign-ins kept in the desktop keyring are missing inside (Claude Code's login is unaffected).
- **Threat model (README):** a program with the Wayland socket can open windows and read the clipboard while it has focus. On compositors that offer screen-capture or virtual-keyboard protocols to every app (wlroots-based ones such as sway), it can also see the screen and type into other windows.
- **Import variables:** `${masen.UserID}` is the numeric uid. `${masen.WaylandDisplay}` is `$WAYLAND_DISPLAY`, or `wayland-0` when that is unset or empty, so it is never empty and the starter imports over SSH too (the run then refuses the missing socket until the VS Code lines are deleted). Refused: a value containing `/` (absolute paths included), `.` and `..` (`/run/user/<uid>/..` would mount all of `/run/user`), e.g. `line N: cannot expand ${masen.WaylandDisplay}: WAYLAND_DISPLAY is "/x/y", not a socket name; write the socket path into the template instead`; plus the control-character and YAML-punctuation refusal of `${masen.WorkingDirectory}`. `XDG_RUNTIME_DIR` is not read at import. `ImportText` stays pure: `hostrun` reads the uid and environment and passes them in.

## Out of scope
- New masen code beyond the two import variables, including a `wayland: true` setting (parked in IDEAS).
- X11/XWayland, D-Bus, portals, audio, screen sharing.
- Snap and Flatpak installs of VS Code; editors other than VS Code.
- Saving VS Code changes made inside the sandbox (settings, installed extensions).
- Removing `claude: ide` or changing the Vision's exception for it; decided later.
- Labelling the sandboxed window (e.g. a SANDBOXED title).
- A separate VS Code template; Codex in the starter or the README.
- A README "What works today" line in a task: added when the feature finishes.

## Try-out results (Wayland desktop, by hand)
VS Code opens next to the host's and Claude Code works in it, with a hand-written try-out profile (in git history at `0bf7e60`). The host names above were enough. Answers: `~/.config/Code` needs `overlay`, `~/.vscode/extensions: ro` works, Chromium's sandbox starts, and the `/run/user/<uid>` folder's mode caused no problem.

## Tasks

### 02-import-variables
- **Status:** done
- **Goal:** `${masen.UserID}` and `${masen.WaylandSocket}` as in Design, with their errors and the longer "known" list.
- **Touches:** internal/profile/ (import.go and its tests), internal/hostrun/ (import), README.md ("Creating a profile", the `unknown variable` example, the new errors)
- **Depends on:** none
- **Architecture:** Components, Test commands
- **Done when:** unit tests cover both values, an absolute `WAYLAND_DISPLAY`, each error and the updated "known" list; the README quotes them; all Test commands pass.

### 01-vscode-template
- **Status:** replaced by 03-wayland-display and 04-starter-vscode (branch at `6156965`, never merged; its README section can be reused)

### 03-wayland-display
- **Status:** to do
- **Goal:** `${masen.WaylandSocket}` becomes `${masen.WaylandDisplay}` as in Design, with its fallback and refusals.
- **Touches:** internal/profile/, internal/hostrun/, README.md (the variables paragraph, the "known" list, the errors)
- **Depends on:** none
- **Architecture:** Components, Test commands
- **Done when:** unit tests cover the value, the `wayland-0` fallback and each refusal; the README quotes them; all Test commands pass.

### 04-starter-vscode
- **Status:** to do
- **Goal:** the starter holds only Claude Code, VS Code (socket line as in Design), git and gh; Codex leaves the starter and the README entirely. README: a VS Code example block, the start command with `VSCODE_CLI=1`, expected noise, the Wayland threat-model entry (reuse `git show 6156965:README.md`), and every description of the starter updated; unverified points stay marked.
- **Touches:** templates/starter.yaml.tmpl, internal/profile/ (starter test), README.md
- **Depends on:** 03-wayland-display
- **Architecture:** Components, Test commands
- **Done when:** the starter test keeps the template equal to the README examples and imports it; no README text names Codex; all Test commands pass.
