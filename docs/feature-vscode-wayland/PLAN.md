# VS Code in the sandbox (Wayland spike)

## Why
With `claude: ide`, VS Code runs outside the sandbox with all of your rights, and the link is a route around the proxy to a port on your computer. This spike runs VS Code itself in masen on a Wayland desktop, with Claude Code's extension and CLI inside it. That way all traffic goes through the allowlist, and the editor sees only the project. The try-out then shows whether this can replace the `claude: ide` link.

## Design
A profile with existing mounts, `env` and `allow`, plus two new import variables so that a template needs no hand-adapted socket path.
- **Wayland:** the profile mounts `${masen.WaylandSocket}: ro` and passes `WAYLAND_DISPLAY` and `XDG_RUNTIME_DIR` through `env`. No X11, D-Bus, audio or portals. GPU optional: `/dev/dri/renderD128: dev`; without it Chromium draws in software.
- **Install:** VS Code from the .deb or .rpm package, under `/usr`, which the sandbox already sees. Snap and Flatpak installs won't work.
- **Start:** the Electron binary directly, not the `code` launcher, which detaches and exits: `masen env VSCODE_CLI=1 /usr/share/code/code --ozone-platform=wayland --password-store=basic .`. `VSCODE_CLI=1` keeps masen's `PATH`: without it VS Code reads its environment from `$SHELL -i -l -c`, where Debian's `/etc/profile` resets `PATH`, and `claude` isn't found in the integrated terminal. `--password-store=basic` because there is no D-Bus and so no OS keyring. Chromium's own sandbox works inside masen; its `/dev/shm` is the sandbox's private one.
- **Data:** the host's own VS Code files at their usual paths, so no folder flags: `~/.config/Code: overlay` (VS Code writes logs and state there; `ro` fails at startup, writes are gone after the run) and `~/.vscode/extensions: ro`. Install extensions, Claude Code's included, on the host. Nothing from the sandbox runs on the host later. Cost: the sandbox can read all of it, including every extension's `globalStorage`.
- **Next to the host's VS Code (required):** the sandboxed one starts while the host's is open; `/run` is private, so neither finds the other's IPC sockets.
- **Claude Code:** the extension and the `claude` CLI talk over the sandbox's own loopback, so the `claude: ide` link isn't needed. Credentials as in the README's Claude Code example.
- **Network:** through the proxy variables masen already sets: `api.anthropic.com`, `platform.claude.com`, `claude.ai`, `marketplace.visualstudio.com`. `update.code.visualstudio.com` is not allowed: VS Code can't update `/usr` from inside.
- **Expected noise:** software rendering without `/dev/dri`, no D-Bus, the update host refused, and host sign-ins kept in the desktop keyring are missing inside (Claude Code's login is unaffected).
- **Threat model (README):** a program with the Wayland socket can open windows and read the clipboard while it has focus. On compositors that offer screen-capture or virtual-keyboard protocols to every app (wlroots-based ones such as sway), it can also see the screen and type into other windows.
- **Import variables:** `${masen.UserID}` is the numeric uid. `${masen.WaylandSocket}` is `$WAYLAND_DISPLAY` if absolute, else `$XDG_RUNTIME_DIR/$WAYLAND_DISPLAY`. Read only when used; unset (or a relative `XDG_RUNTIME_DIR`) is an error naming the line and the variables, e.g. `line N: cannot expand ${masen.WaylandSocket}: WAYLAND_DISPLAY is not set; run --import in your Wayland session or use a template without ${masen.WaylandSocket}`. Same control-character and YAML-punctuation refusal as `${masen.WorkingDirectory}`. `ImportText` stays pure: `hostrun` reads the uid and environment and passes them in.

## Out of scope
- New masen code beyond the two import variables, including a `wayland: true` setting (parked in IDEAS).
- X11/XWayland, D-Bus, portals, audio, screen sharing.
- Snap and Flatpak installs of VS Code; editors other than VS Code.
- Saving VS Code changes made inside the sandbox (settings, installed extensions).
- Removing `claude: ide` or changing the Vision's exception for it; decided later.
- Labelling the sandboxed window (e.g. a SANDBOXED title).

## Try-out results (Wayland desktop, by hand)
VS Code opens next to the host's and Claude Code works in it, with the profile in `vscode-try.yaml.tmpl` (this folder). The host names above were enough. Answers: `~/.config/Code` needs `overlay`, `~/.vscode/extensions: ro` works, Chromium's sandbox starts, and the `/run/user/<uid>` folder's mode caused no problem.

## Tasks

### 02-import-variables
- **Status:** to do
- **Goal:** `${masen.UserID}` and `${masen.WaylandSocket}` as in Design, with their errors and the longer "known" list.
- **Touches:** internal/profile/ (import.go and its tests), internal/hostrun/ (import), README.md ("Creating a profile", the `unknown variable` example, the new errors)
- **Depends on:** none
- **Architecture:** Components, Test commands
- **Done when:** unit tests cover both values, an absolute `WAYLAND_DISPLAY`, each error and the updated "known" list; the README quotes them; all Test commands pass.

### 01-vscode-template
- **Status:** to do
- **Goal:** `templates/vscode.yaml.tmpl` and a README section "VS Code in the sandbox", from the try-out profile and Design: `${masen.WaylandSocket}: ro`, the start command with `VSCODE_CLI=1`, expected noise, the Wayland threat-model entry; unverified points stay marked.
- **Touches:** templates/, internal/profile/ (template test), README.md
- **Depends on:** 02-import-variables
- **Architecture:** Components, Test commands
- **Done when:** a test keeps the template equal to the README block and imports it with fixed test values, and all Test commands pass.
