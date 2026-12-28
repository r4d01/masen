# Recipes

Project files for common tools. Copy one into a project file of your working directory with `masen --import` (a saved `.yaml.tmpl` file or an `https` URL), then read the summary with `masen true` before you run anything.

**Read this first.** The recipes below put all grants at the top level of a project file. Then every entrypoint and any program that you start with plain `masen PROGRAM` gets all of them. If one project file holds the Claude Code credentials and the GitHub CLI login, `vscode` and `claude` can read both, and can send them to every allowed host. To limit this, put the grants of each tool in a named profile and list the profiles in the `use` list of each entrypoint (see [profiles.md](profiles.md)). The starter template (below) does this. Give a directory only what its programs need.

Only the VS Code recipe was tried by hand. The Claude Code, Git and GitHub CLI recipes have not been run under masen yet: treat them as a starting point and don't take them as proof that the tool works.

Every recipe assumes the program's installed files are mounted, because the sandbox sees nothing else of your home directory. Paths such as `~/.local/share/claude` are examples: adapt them to where you installed the tool.

## Git

Verified: git over HTTPS works through the allowlist. Not verified: whether your setup needs more files, such as a credential helper. SSH keys for `git@` remotes are not covered, because this project file allows HTTPS only.

```yaml
mounts:
  ~/.gitconfig: ro                   # your identity and settings; some setups use ~/.config/git/config; adapt
allow:
  - github.com                       # git over HTTPS
```

Risk: the program can read your `.gitconfig`, and so any value you keep in it. The program can also change `.git/hooks/` and `.git/config` in the working directory, which run on the host later. Review them (`git diff` does not show them) before you run anything in the project outside masen.

```sh
cd ~/src/myproject
masen git status
```

`git commit` needs an identity: mount `~/.gitconfig` `ro`, or pass `GIT_AUTHOR_*` and `GIT_COMMITTER_*` through `env`.

## GitHub CLI

Not verified.

```yaml
mounts:
  ~/.config/gh/: ro                  # gh's settings and login; may hold the token
allow:
  - github.com                       # git over HTTPS
  - api.github.com                   # the GitHub API
env:
  # - GH_TOKEN                       # instead of mounting ~/.config/gh/
```

Risk: `hosts.yml` in `~/.config/gh/` may hold your GitHub token in plain text. The program can read it and send it to every allowed host. With `GH_TOKEN` instead, the token is readable by the program just the same; the summary shows the name highlighted. Don't write the value into the project file, only the name; the value stays in your host environment.

```sh
cd ~/src/myproject
masen gh pr list
```

## Claude Code

Not verified. Built from Claude Code's documentation as of 2026-12-09.

```yaml
mounts:
  ~/.local/share/claude: ro          # the installed program; adapt
  ~/.local/bin/claude: ro            # its launcher; adapt
  ~/.claude/.credentials.json: rw    # credentials; rw keeps in-place writes, overlay loses all writes
  ~/.claude.json: overlay            # stops the theme and trust prompts; overlay: holds mcpServers
  ~/.claude/settings.json: overlay   # e.g. permissions.defaultMode; overlay: holds hooks
  ~/.claude/projects/${masen.ClaudeCodeEscapedWorkingDirectoryPath}/: rw  # this directory's sessions and auto-memory; must exist: mkdir -p it
allow:
  - api.anthropic.com                # model requests
  - platform.claude.com              # token exchange and refresh
  - claude.ai                        # account authentication
env:
  - CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC   # optional: turns off updater, telemetry and the like
  # - CLAUDE_CODE_OAUTH_TOKEN        # instead of the credentials file (from `claude setup-token`)
  # - ANTHROPIC_API_KEY              # or an API key, instead of the credentials file
entrypoints:
  - name: claude
    command: [env, DISABLE_AUTOUPDATER=1, claude]
    description: Claude Code without its updater
```

Risks:

- The credentials file is rewritten when the agent refreshes its token. Mounted `rw`, an in-place write is kept, but a refresh that replaces the file can fail (see [how programs save a file](mounts.md#how-programs-save-a-mounted-file)). The file is readable and writable by the agent and by any program it runs, which can send it to every allowed host. Mounted `overlay`, the agent can read it but refreshes are lost after the run, so you may have to log in again on the host.
- With a token in `env` instead of the credentials file, the agent can read the token just the same.
- The session directory also holds Claude's auto-memory, which later Claude sessions on the host load. What the agent writes there reaches the host.
- `~/.claude/settings.json` can hold hooks. Mounted `overlay`, the agent can read them but its changes are gone after the run.

Notes:

- The session line is the only one that depends on the directory: Claude names a directory's session directory after its path, with every character that isn't an ASCII letter or digit replaced by `-`. masen doesn't create it, so run `mkdir -p` on the host first. The starter template (below) uses a variable for the name, so it works in every directory.
- `DISABLE_AUTOUPDATER=1` is set in the entrypoint command, not the project file, so on the host Claude Code keeps updating. Its updater can't replace the read-only program and would keep reporting "auto update failed".
- Log in on the host first. A browser login inside the sandbox redirects to a callback on the sandbox's own loopback, which your browser can't reach. If you must log in inside, use a device-code or pasted-code flow.
- Claude Code talks HTTPS to port 443 through the proxy variables masen sets, so a plain host name in `allow` is enough.

```sh
cd ~/src/myproject
masen true      # check the summary first
masen --entrypoint claude
```

Unknown: whether the agent needs other files; whether `overlay` is enough for the credentials and any other file; whether a login inside the sandbox works; whether every code path of the agent (MCP servers, plugin and update checks) honours the proxy variables.

## VS Code

Tried by hand on Debian with GNOME Wayland. VS Code runs inside masen, with Claude Code's extension and `claude` in its terminal. All traffic goes through the allowlist, and the editor sees only the working directory. The extension and `claude` talk over the sandbox's own loopback.

Requirements: a Wayland desktop; VS Code installed from the `.deb` or `.rpm` package (under `/usr`; Snap and Flatpak installs won't work); its extensions installed on the host; and the Claude Code recipe above, so that `claude` runs in the terminal.

```yaml
mounts:
  /run/user/${masen.UserID}/${masen.WaylandDisplay}: ro   # the Wayland socket of your session
  ~/.config/Code: overlay            # VS Code writes logs and state here; ro fails at startup
  /usr/bin/xdg-open: hide            # a clicked link fails instead of starting a browser with an empty profile; delete on a host without it
  ~/.vscode/extensions: ro           # host extensions, Claude Code's included; install them on the host
  # /dev/dri/renderD128: dev         # optional GPU; without it Chromium draws in software
allow:
  - marketplace.visualstudio.com     # extension gallery
env:
  - WAYLAND_DISPLAY                  # the socket's name, as on the host
  - XDG_RUNTIME_DIR                  # the directory that holds it, as on the host
entrypoints:
  - name: vscode
    command: [env, VSCODE_CLI=1, DISABLE_AUTOUPDATER=1, /usr/share/code/code, --ozone-platform=wayland, --password-store=basic, .]
    description: VS Code on Wayland, with Claude Code's extension
```

Risks:

- The Wayland socket. A program with the socket can open windows and read the clipboard while it has focus. On compositors that offer screen-capture or virtual-keyboard protocols to every app (wlroots-based ones such as sway), it can also see the screen and type into other windows.
- The sandbox can read all of `~/.config/Code` and `~/.vscode/extensions`, including every extension's `globalStorage`.
- The `dev` line for `/dev/dri/renderD128` exposes the GPU device node to the program. Leave it out unless you want hardware drawing.

```sh
cd ~/src/myproject
masen true      # check the summary first
masen --entrypoint vscode
```

- **Start.** The `vscode` entrypoint runs the Electron binary directly, because the `code` launcher detaches and exits. `DISABLE_AUTOUPDATER=1` is inherited by `claude` in the terminal. `VSCODE_CLI=1` keeps masen's `PATH`: without it VS Code reads its environment from `$SHELL -i -l -c`, where Debian's `/etc/profile` resets `PATH`, and `claude` isn't found in the integrated terminal. `--password-store=basic` because there is no D-Bus and so no OS keyring. Chromium's own sandbox works inside masen.
- **Desktop theme.** VS Code learns the desktop's dark or light mode from the desktop portal over D-Bus, which the sandbox doesn't have, so with `window.autoDetectColorScheme` it always picks the light theme. On GNOME, set `GTK_THEME` when you start it. An entrypoint can't do this, because `command` runs without a shell and `$(...)` is not expanded, so type the command; the shell on the host reads the mode once, so a later switch shows after a restart:
  ```sh
  masen env VSCODE_CLI=1 DISABLE_AUTOUPDATER=1 GTK_THEME="Adwaita$(gsettings get org.gnome.desktop.interface color-scheme | grep -q dark && echo :dark)" /usr/share/code/code --ozone-platform=wayland --password-store=basic .
  ```
- **Next to the host's VS Code.** The sandboxed one starts while the host's is open; `/run` is private, so neither finds the other's IPC sockets.
- **Data.** `~/.config/Code` is `overlay` (`ro` fails at startup; what VS Code writes is gone after the run) and `~/.vscode/extensions` is `ro`. Settings and extensions installed inside the sandbox are not saved.
- **Network.** Only the hosts above. `update.code.visualstudio.com` is not allowed: VS Code can't update `/usr` from inside.
- **Expected noise.** Software rendering without `/dev/dri/renderD128`, no D-Bus messages, the refused update host, and missing host sign-ins that the desktop keyring holds (Claude Code's login is unaffected).
- **Not verified.** The GPU line, distributions other than Debian, and compositors other than GNOME Wayland.

## The starter template (advanced)

`templates/starter.yaml.tmpl` in the masen repository combines the Claude Code, VS Code, and Git recipes and an SSH profile in one project file, with `claude` and `vscode` entrypoints. Import it from your checkout or from its raw URL:

```sh
cd ~/src/myproject
masen --import ~/opt/masen-src/templates/starter.yaml.tmpl
# Instead, after you read the remote template, use this command:
# masen --import https://raw.githubusercontent.com/r4d01/masen/main/templates/starter.yaml.tmpl
```

The template has an empty top level and four profiles: `claude`, `vscode`, `git` and `ssh`. Each entrypoint runs a fixed command and gets only the profiles in its `use` list. For example, `claude` always runs `env DISABLE_AUTOUPDATER=1 claude`: masen does not accept extra arguments for an entrypoint.

| Entrypoint | Profiles | Does not get |
|---|---|---|
| `claude` | `claude`, `git`, `ssh` | the Wayland socket |
| `vscode` | `vscode`, `git` | the Claude Code credentials and the SSH key |

The `ssh` profile is for `git@github.com` remotes. It mounts one private key, `~/.ssh/id_ed25519`, and allows `github.com:22`. If your key has a different name, change the path and select the key in `~/.ssh/config` with `IdentityFile`. If `~/.ssh/config` does not exist, create it with `touch ~/.ssh/config`. `known_hosts` is `overlay`, so a host key that ssh adds is discarded at exit. If you do not use SSH, remove `ssh` from the `use` list of `claude`: masen refuses to start if a file is missing.

Risk: the program can read the private key and send it to every allowed host. Use a key with few rights, for example a deploy key for one repository.

A program that you start with plain `masen PROGRAM` gets none of these grants. To use the Claude Code extension in VS Code, add `claude` to the `use` list of `vscode`. Then `vscode` can read the Claude Code credentials. Delete the profiles and entrypoints that you do not need, change the lines marked `adapt`, then run `masen --inspect --entrypoint NAME` and read the summary.

It does not run on a host without the listed tools. `masen true` checks only the top level, so it passes when the Claude files are missing. To check the Claude mounts, run `masen --inspect --entrypoint claude`: it fails when a Claude path does not exist.

A project file can use four variables. The recipes and the starter template use the directory name for Claude Code, the user ID and the Wayland display. The project file keeps the names as written. masen expands them on every run (see [profiles.md](profiles.md#variables)):

- `${masen.WorkingDirectory}`: the working directory's physical path.
- `${masen.ClaudeCodeEscapedWorkingDirectoryPath}`: the name Claude Code gives that directory under `~/.claude/projects/`. In a new directory, that directory may not exist yet: make it with `mkdir -p` on the host.
- `${masen.UserID}`: your numeric user id.
- `${masen.WaylandDisplay}`: `$WAYLAND_DISPLAY`, or `wayland-0` when that is unset or empty.
