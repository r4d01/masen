# VS Code in the sandbox (Wayland spike)

## Why
With `claude: ide`, VS Code runs outside the sandbox with all of your rights, and the link is a route around the proxy to a port on your computer. This spike runs VS Code itself in masen on a Wayland desktop, with Claude Code's extension and CLI inside it. That way all traffic goes through the allowlist, and the editor sees only the project. The try-out then shows whether this can replace the `claude: ide` link.

## Design
No new masen code: a profile with existing mounts, `env` and `allow` is enough. The try-out comes first; the template is written from what worked.
- **Wayland:** the profile mounts `/run/user/<uid>/wayland-0: ro` (your own uid and socket name) and passes `WAYLAND_DISPLAY` and `XDG_RUNTIME_DIR` through `env`. No X11, D-Bus, audio or portals. GPU optional: `/dev/dri/renderD128: dev`, else VS Code's `--disable-gpu`.
- **Install:** VS Code from the .deb or .rpm package, under `/usr`, which the sandbox already sees. Snap and Flatpak installs won't work.
- **Start:** the Electron binary directly, not the `code` launcher, which detaches and exits: `masen /usr/share/code/code --ozone-platform=wayland --password-store=basic .`. `--password-store=basic` because there is no D-Bus and so no OS keyring. Chromium's `/dev/shm` is the sandbox's private, writable one.
- **Data:** the host's own VS Code files at their usual paths, so no folder flags: `~/.config/Code: ro` and `~/.vscode/extensions: ro`. Host extensions are usable and never changed; one installed inside doesn't persist, so install Claude Code on the host. Nothing from the sandbox runs on the host later. Cost: the sandbox can read all of it, including every extension's `globalStorage`.
- **Next to the host's VS Code (required):** the sandboxed one must start while the host's is open. It should: `/run` is private, so neither finds the other's IPC sockets. Lock files in the user-data folder may still interfere.
- **Claude Code:** the extension and the `claude` CLI talk over the sandbox's own loopback, so the `claude: ide` link isn't needed. Credentials as in the README's Claude Code example.
- **Network:** through the proxy variables masen already sets. Known hosts: `api.anthropic.com`, `platform.claude.com`, `claude.ai`, `marketplace.visualstudio.com`. `update.code.visualstudio.com` is not allowed: VS Code can't update `/usr` from inside, and occasional update errors are fine.
- **Threat model (README):** a program with the Wayland socket can open windows and read the clipboard while it has focus. On compositors that offer screen-capture or virtual-keyboard protocols to every app (wlroots-based ones such as sway), it can also see the screen and type into other windows.

**Open questions, answered by the try-out:**
- Which exact extension download and CDN host names are needed? The refusals list shows them; the allowlist takes exact names only.
- Does Chromium's own sandbox start inside bubblewrap? If not, use `--no-sandbox`; bubblewrap still holds.
- Does VS Code work with `~/.config/Code` and `~/.vscode/extensions` read-only? A folder where it fails or misbehaves switches to `overlay` (writes stay in memory, gone after the run).
- Does anything mind that the `/run/user/<uid>` folder bubblewrap creates for the mount isn't mode 0700?

## Out of scope
- New masen code, including a `wayland: true` setting (parked in IDEAS).
- X11/XWayland, D-Bus, portals, audio, screen sharing.
- Snap and Flatpak installs of VS Code; editors other than VS Code.
- Saving VS Code changes made inside the sandbox (settings, installed extensions).
- Removing `claude: ide` or changing the Vision's exception for it; decided after the try-out.
- Labelling the sandboxed window (e.g. a SANDBOXED title).

## Try-out (by hand, on the Wayland desktop, before 01)
1. `cd` into a test project; create its profile with `masen --import` from a hand-written `.yaml.tmpl`: mounts `/run/user/<uid>/wayland-0: ro`, `~/.config/Code: ro`, `~/.vscode/extensions: ro`, optionally `/dev/dri/renderD128: dev`, plus the README's Claude Code entries; `env`: `WAYLAND_DISPLAY`, `XDG_RUNTIME_DIR`; `allow`: the known hosts above.
2. `masen true`: the summary shows the socket, the two folders, the variables and the hosts.
3. With the host's VS Code open, run the start command. Check: a window opens; the explorer shows only the project; File > Open can't see other host folders (e.g. `~/Documents`).
4. Claude Code extension starts, is logged in, answers a prompt and shows a diff in the editor.
5. Close the window: masen exits; the refusals list names the blocked hosts. Add the needed ones to `allow`, rerun, repeat until 4 works.
6. Note every answer to the open questions, every flag or mode change, and the final profile, for task 01.

## Tasks

### 01-vscode-template
- **Status:** to do
- **Goal:** `templates/vscode.yaml.tmpl` and a README section "VS Code in the sandbox", written from the profile and start command that worked in the try-out, with the Wayland threat-model entry; the socket line is marked to adapt (no import variable holds the uid); unverified points stay marked.
- **Touches:** templates/, internal/profile/ (template test), README.md
- **Depends on:** the try-out results
- **Architecture:** Components, Test commands
- **Done when:** a test keeps the template equal to the README block and imports it without errors, and all Test commands pass.
