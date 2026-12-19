# masen

> ‘Of the fact that they know what is the surest way to put a man out of action – in other words, they know what they’re doing. Look at it this way. Granted that they do have intelligence; then that would leave us with only one important superiority – sight. We can see, and they can’t. Take away our vision, and the superiority is gone. Worse than that – our position becomes inferior to theirs because they are adapted to a sightless existence, and we are not.’
> – Walter Lucknor, *The Day of the Triffids*

*masen keeps the triffids staked and your eyes open: every run shows exactly what the agent can reach.*

Run untrusted software (scripts, build tools, AI agents, ...) on Linux in a sandbox that sees only the current folder, read-only system folders, the paths you mount, and the network hosts you allow. A single Go binary built on [bubblewrap](https://github.com/containers/bubblewrap).

## Warning

> **DO NOT MOUNT SENSITIVE DATA YOU DON'T WANT TO SHARE WITH THE AGENT. DO NOT MOUNT FOLDERS WITH LINKS TO SENSITIVE DATA.**

masen prints this before every run. What to mount is your decision and your responsibility: masen does not refuse a mount because of what it contains. Anything you mount or pass in (`~/.ssh`, an agent's credentials, a token in `env`, the Docker socket) is readable inside the sandbox, and a program that can read it can send it to every host you allow. The current folder is read-write: the program can read, change or delete all of it, so commit or back up first. See [Threat model](#threat-model-and-known-limitations).

## Why masen

In John Wyndham's *The Day of the Triffids*, Bill Masen works with triffids: useful but dangerous plants, kept staked so they can do no harm. `masen` does the same with untrusted software: you decide which tools, folders, files and network hosts a program can reach, and masen keeps it from harming the host. His colleague Walter Lucknor warned that people stay safe only while they can still see, so masen also shows on every run exactly what the program can reach. Sight stands for your oversight: the summary is printed on every run, and the configuration stays out of the program's reach.

## What works today

- Run any program in the sandbox, with terminal relay, signal forwarding and its exit code (125 for masen's own errors).
- Entrypoints: commands saved in the profile, started with `--entrypoint NAME`, or by plain `masen` (directly when there is one, otherwise from a menu).
- Default view: the current folder read-write, system folders read-only with sensitive `/etc` files hidden, a fresh in-memory home.
- Mounts with the modes `hide`, `ro`, `overlay`, `rw` and `dev`, in the profile or with `--mount`.
- One profile per folder, created with `--import` from a `.yaml.tmpl` file or `https://` URL and changed with `--edit`.
- Save and run check a profile the same way: `--import` and `--edit` keep your text and report the first error the next run would give.
- The starter template for Claude Code, VS Code, Git and GitHub CLI, with `claude` and `vscode` entrypoints.
- VS Code itself in the sandbox on a Wayland desktop, with Claude Code inside it and the network through the allowlist.
- Network only through the proxy, to allowlisted hosts: plain HTTP, HTTPS and ssh tunnels; refused requests listed after the run.
- Exposed ports with `--port` or `ports:`.
- A warning and a summary of everything the sandbox can reach, before every run.
- Input errors name the valid forms and the next step: entrypoint commands, ports, `--mount` modes and unknown entrypoint names; every masen error starts with `masen:`.

## Requirements and installation

- Linux with unprivileged user namespaces.
- [bubblewrap](https://github.com/containers/bubblewrap) (`bwrap`) on `PATH`, not setuid. The `overlay` mount mode needs bubblewrap 0.11.0 or newer and Linux 5.11 or newer.
- To build: Go 1.24 or newer. (On Debian 13: `apt install golang-go bubblewrap`.)

Build a static binary and install it **outside any project folder**:

```sh
git clone <repository-url> ~/opt/masen-src      # not inside a project you sandbox
cd ~/opt/masen-src
CGO_ENABLED=0 go build -trimpath -o masen ./cmd/masen
install -m 0755 masen ~/.local/bin/masen
```

Release builds for both targets:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o dist/masen-linux-amd64 ./cmd/masen
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o dist/masen-linux-arm64 ./cmd/masen
```

masen is never setuid. It refuses to run when its own binary, or the `bwrap` it uses, lies inside the current folder or an `rw` mount, because the program could replace it and the next run would execute that code on the host. For the same reason you cannot run masen from inside the folder it sandboxes, including its own source checkout.

## Usage

```
masen [--mount PATH[:MODE]]... [--port ENTRY]... PROGRAM [ARGS...]
masen [--mount PATH[:MODE]]... [--port ENTRY]... [--entrypoint NAME]
masen --edit
masen --import FILE.yaml.tmpl|https://URL.yaml.tmpl
```

| Option | Meaning |
|---|---|
| `--mount PATH[:MODE]` | Add a mount for this run only; repeatable. `MODE` is `hide`, `ro` (the default), `overlay`, `rw` or `dev` (device nodes only). The value is split at its last colon, so a path may contain colons: `/data/a:b:ro` mounts `/data/a:b` read-only. If the part after the last colon is not a mode (also empty, as in `.env:rww`, `/data/a:b` or `/data/a:b:`), it is an error `masen: --mount "/data/a:b": "b" is not a mount mode (use hide, ro, overlay, rw or dev); a path containing a colon needs an explicit mode, for example PATH:ro` (125). Same checks as profile mounts. |
| `--port ENTRY` | Expose a TCP port that the program listens on in the sandbox, for this run only; repeatable. ENTRY is `PORT`, `HOSTPORT:PORT` or `ADDRESS:HOSTPORT:PORT`, for example `3000` or `8080:3000`. See [Exposed ports](#exposed-ports). |
| `--entrypoint NAME` | Run the entrypoint `NAME` of the profile instead of a program. Takes no program and no `--edit` or `--import`, and can be given once. See [Entrypoints](#entrypoints). |
| `--edit` | Edit the current folder's existing profile in your editor. Takes no other option. |
| `--import SOURCE` | Create the current folder's profile from a `.yaml.tmpl` template, a local file or an `https://` URL, after you have edited it. Takes no other option. See [Creating a profile](#creating-a-profile). |
| `-h`, `--help` | Show usage, exit 0. |

`--edit` and `--import` take no other option: with `--mount`, `--port`, a program or each other (or a second `--import`), it is a usage error (125) that names the one that came first, for example `masen: --import takes no other option`. `--import` without a value, or with an empty one, is `masen: --import needs a template file or URL` (125). After the program, `--import` is the program's own argument: `masen ls --import x` runs `ls`. The same holds for `--entrypoint`.

#### Entrypoints

An entrypoint is a named command of the profile (see [Profiles](#profiles)). Without a program, masen picks one before the warning and the summary, and `--mount` and `--port` combine with all of these:

- `masen --entrypoint NAME` runs that entrypoint. Three errors (125) say what is wrong: without a profile `masen: --entrypoint NAME needs a profile, and there is none for this folder; create one with masen --import <file or URL>`; with a profile that has no entrypoints `masen: --entrypoint NAME: the profile has no entrypoints; add them with masen --edit`; and for an unknown name `masen: no entrypoint "NAME" in the profile; entrypoints: a, b, c`. Lists show at most 10 names, then `and N more`. `--entrypoint` with a program is `masen: --entrypoint takes no program`, with `--edit` or `--import` it is `masen: --edit takes no other option` (or `--import`), a second one is `masen: --entrypoint can be given only once`, and without a name `masen: --entrypoint needs a name` (all usage errors, 125).
- Plain `masen` runs the only entrypoint directly. With two or more it shows a menu on the terminal: one row per entrypoint, `[x]` on the current row and `[ ]` on the others, then the first line of its description, with control characters escaped, and below the rows `↑/↓ move · Enter run · Esc cancel · masen --edit changes the list`. Rows are cut to the screen width minus one column (a character outside ASCII counts as two columns). Up and Down move, Enter runs, Esc or Ctrl-C cancels with `masen: no entrypoint chosen` (125). When the rows and the footer are taller than the screen the menu is not shown: `masen: the entrypoint menu doesn't fit the terminal; use --entrypoint NAME or give a program` (125). The menu is cleared before the summary. `SIGINT`, `SIGTERM`, `SIGHUP` or `SIGQUIT` sent to masen while the menu is shown clear it, restore the terminal and end masen by that signal (`SIGQUIT`: exit code 131). It needs stdin and stderr to be terminals; otherwise it is `masen: choosing an entrypoint needs a terminal; use --entrypoint NAME or give a program; entrypoints: a, b, c` (125, at most 10 names, then `and N more`).
- With no entrypoint, plain `masen` is the usage error `masen: no program to run and no entrypoint in the profile; give a program, or add entrypoints with masen --edit`, or without a profile `masen: no program to run and no profile; give a program, or create a profile with masen --import <file or URL>` (125).

Parsing stops at the first argument that is not an option, so everything after `PROGRAM` goes to it unchanged. Only mounts and ports have a command-line form; the allowlist and environment variables are set only in the profile, so network and environment access is always written down.

All of masen's own output (warning, summary, refusals, errors) goes to stderr, so the program's stdout stays clean. Output is coloured on a terminal and respects `NO_COLOR`. Strings that come from the sandbox or the profile are printed escaped.

Example:

```sh
cd ~/src/myproject
masen true                                  # the summary, then a program that does nothing
masen --mount ~/notes:ro go build ./...     # run with one more mount for this run
masen --port 3000 npm run dev               # open http://localhost:3000 in the host browser
masen --entrypoint claude                   # run an entrypoint of the profile
masen --edit                                # change this folder's profile
```

When the program is an entrypoint (named, the only one or chosen from the menu), the summary has a line `Entrypoint: NAME` after the profile line. It shows the name only, never the command's arguments. A program given on the command line has no such line.

Without a profile file for the current folder, masen runs with the defaults, and the summary starts with `Profile: none for this folder, using the defaults; masen --import <file or URL> creates <path>`, so you can see where the profile goes. With one, the line is `Profile: <path>`. See [Editing profiles](#editing-profiles).

The summary, which every run prints, looks like this (shortened):

```
DO NOT MOUNT SENSITIVE DATA YOU DON'T WANT TO SHARE WITH THE AGENT. DO NOT MOUNT FOLDERS WITH LINKS TO SENSITIVE DATA.

Profile: /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml
Entrypoint: build
Mounts:
  /home/you/.gitconfig  ro  profile
  /home/you/notes  ro  command line
  /home/you/src/myproject/.env  hide  profile
  /home/you/.cache/go-build  overlay  profile
  /home/you  empty writable in-memory home, discarded after the run
  /home/you/src/myproject  rw  current folder
  system folders (ro): /bin -> usr/bin, /etc, /lib -> usr/lib, /sbin -> usr/sbin, /usr
  hidden in /etc (10): /etc/environment, /etc/fstab, /etc/machine-id, ...
  /etc/ssh/ssh_config  generated by masen
  /run/masen/masen  masen itself (ro)
  fixed private: /tmp /run /dev /proc
Ports:
  127.0.0.1:3000 -> sandbox 3000  command line
Network:
  proxy.golang.org
  github.com
  github.com:22
  [::1]:8080
Environment (names only):
  GOFLAGS, HOME, HTTPS_PROXY, ..., GITHUB_TOKEN (unset)
```

`rw` mounts and sockets are highlighted, and so are host addresses that are not loopback for exposed ports (marked `open to the network`), and so are environment names that look secret (`*TOKEN*`, `*SECRET*`, `*PASSWORD*`, `*KEY*`, `*CREDENTIAL*`). Read the summary every time.

### Creating a profile

`masen --import SOURCE` creates the current folder's profile from a template: a file whose name ends in `.yaml.tmpl`, given as a local path or as an `https://` URL. It needs no `bwrap`, and it never changes a profile that exists.

```sh
cd ~/src/myproject
masen --import ./agents.yaml.tmpl
masen --import ~/opt/masen-src/templates/starter.yaml.tmpl
masen --import https://raw.githubusercontent.com/r4d01/masen/main/templates/starter.yaml.tmpl
```

`templates/starter.yaml.tmpl` in the masen repository (the checkout from [Requirements and installation](#requirements-and-installation), or its raw URL) is a starting point: it holds the parts for Claude Code, VS Code, git and the GitHub CLI. Only VS Code was tried by hand. Delete the parts you don't need and read [Running coding agents](#running-coding-agents) before you use it.

- **Only templates.** The name must end in `.yaml.tmpl`, so a saved profile is never imported by mistake. A source with `://` must be an `https://` URL: `http://` and every other scheme are refused, and so is a redirect to anything but `https://`. A download is limited to 1 MiB and 30 seconds, and masen honours `HTTPS_PROXY` and `NO_PROXY`. A local file is limited to 1 MiB too.
- **Refused as a run is refused.** The folders and files a run refuses are refused here, with the same messages and exit code 125, before anything is read (see [Folders masen refuses to start in](#folders-masen-refuses-to-start-in)). Nothing is read and no editor starts when the profile already exists, whatever it holds.
- **Four variables.** `${masen.WorkingDirectory}` becomes the current folder's physical path and `${masen.ClaudeCodeEscapedWorkingDirectoryPath}` the name Claude Code gives that folder under `~/.claude/projects/` (the path with every character other than an ASCII letter or digit replaced by `-`). `${masen.UserID}` becomes your numeric user id. `${masen.WaylandDisplay}` becomes `$WAYLAND_DISPLAY`, or `wayland-0` when that is unset or empty; it is a socket name, as in `/run/user/${masen.UserID}/${masen.WaylandDisplay}`. Any other `${masen.` name is an error with the line number. A folder whose path contains a control character, or a character YAML can read differently (`"`, `'`, `\`, `#`, `:`, `,`, `[`, `]`, `{` or `}`), refuses `${masen.WorkingDirectory}`; the Claude name works in every folder. `${masen.WaylandDisplay}` is refused when `$WAYLAND_DISPLAY` contains a `/` (an absolute path included), is `.` or `..`, or contains a control character or one of those characters.
- **The first line.** The text starts with `# masen profile for <folder>`, so you see where it goes. Nothing else in the template changes.

You edit the text before anything is saved, in the editor, with the save, the checks and the signals described under [Editing profiles](#editing-profiles): the editor is `$VISUAL`, else `$EDITOR`, else `vi`, on a copy in a private folder, and the profile is saved with mode 0600 (missing folders 0700). The save never replaces a profile that appeared while you were editing; it is a conflict that keeps your text.

If you leave the text as it was, masen asks:

```
Imported profile has not been modified. Do you want to use it anyway? [y/N]
```

`y` or `yes` (any case) goes on to the save. Anything else, including the end of input, prints the following, creates nothing and exits 0.

```
masen: no changes, /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml not saved
```

These messages end the command with exit code 125 and create nothing. The source is read once, after the profile is known not to exist and the project is known to lie outside the profile folder:

```
masen: --import takes a local file or an https:// URL, not http://example.com/x.yaml.tmpl
masen: x.yaml is not a profile template: --import takes a .yaml.tmpl file
masen: /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml already exists; edit it with masen --edit, or remove it to import again
masen: /home/you/.config/masen/work: the current folder overlaps the profile folder /home/you/.config/masen. Fix: run masen from a folder that doesn't contain or lie inside /home/you/.config/masen
masen: cannot read ./missing.yaml.tmpl: open ./missing.yaml.tmpl: no such file or directory; /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml not created
masen: ./agents.yaml.tmpl: line 12: unknown variable ${masen.Foo}; known: ${masen.WorkingDirectory}, ${masen.ClaudeCodeEscapedWorkingDirectoryPath}, ${masen.UserID}, ${masen.WaylandDisplay}
masen: ./vscode.yaml.tmpl: line 4: cannot expand ${masen.WaylandDisplay}: WAYLAND_DISPLAY is "/x/y", not a socket name; write the socket path into the template instead
masen: ./vscode.yaml.tmpl: line 4: cannot expand ${masen.WaylandDisplay}: WAYLAND_DISPLAY is "a#b", which contains a control character or one of the characters YAML can read differently; write the socket path into the template instead
```

Until the text is ready, Ctrl-C ends masen at once, because nothing exists yet that needs cleaning up. After that, signals are handled as for `--edit`.

**Exit codes.** 0 after a save and when you decline the unchanged text; 125 for everything else.

**Inside the sandbox.** Like `--edit`, `--import` can't change your profiles from inside the sandbox (see above). A fetch there goes through masen's proxy and allowlist.

### Writing your own templates

A template is a profile that uses `${masen.*}` variables where it names the folder. Save it as `NAME.yaml.tmpl` outside every project folder and import it in each folder:

```yaml
mounts:
  ${masen.WorkingDirectory}/.env: hide
```

```sh
cd ~/src/myproject
masen --import ~/templates/hide-env.yaml.tmpl
```

Variables are expanded everywhere in the text, comments included, and there is no escape: a comment that mentions `${masen.` must name a known variable. The variables are listed under [Creating a profile](#creating-a-profile).

### Editing profiles

`masen --edit` changes the current folder's existing profile in your editor. It works on the current folder's `project-<hash>.yaml` (see [Profiles](#profiles); the physical path is used), takes no other option (usage error, 125), and refuses the folders and files a run refuses (see [Required permissions](#required-permissions) and [Folders masen refuses to start in](#folders-masen-refuses-to-start-in)): the message is the same, the exit code is 125 and no editor starts. It needs no `bwrap`.

```sh
cd ~/src/myproject
masen --edit
VISUAL="code --wait" masen --edit
```

`--edit` never creates a profile. Without one it prints the following and exits 125:

```
masen: no profile for /home/you/src/myproject; create one with masen --import <file or URL>
```

An existing profile is opened even when its content is invalid, so you can fix it.

**The editor.** masen uses `$VISUAL`, else `$EDITOR`, else `vi`; blank values are skipped. The value is split on white space and no shell is involved, so `VISUAL="code --wait"` works, while quotes and `$` mean nothing. An editor path that contains a space needs a wrapper script or a symlink. The path of the editing copy is added as the last argument. The editor runs on the host, outside the sandbox, with masen's terminal and environment. If it is not found:

```
masen: editor "hx" (from $EDITOR) not found: install it or set VISUAL or EDITOR
```

**The editing copy.** You never edit the profile itself. masen writes a copy (same file name, mode 0600) into a private 0700 folder under `$TMPDIR` (or `/tmp`, so one of them must be writable), and removes the folder when it exits. The copy holds the profile's bytes.

**After the editor.** If the editor exits with a non-zero status or is killed by a signal, masen stops, as `git commit` does: nothing is saved, and the exit code is 125.

```
masen: editor exited with status 1; /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml not changed
```

If you did not change the text, nothing is written and the exit code is 0:

```
masen: no changes, /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml not saved
```

**Checks on save.** The text is saved as you typed it, valid or not, so it is never lost. Right after the save masen runs the checks the next run starts with: the profile format (one document, unknown fields, modes, `allow` entries, bare IPv6, `env` names), `~user` paths, mount paths masen refuses, two entries for the same path once `~` and relative paths are expanded against your home and the project folder (`x` and `/proj/x` are the same entry), `env` names masen sets itself, and the overlap of the project folder or an `rw` mount with the profile folder (see [Mounts](#mounts)). The checks that depend on the host are left to the run: missing paths, symlinks, sockets, devices and executables.

If the text fails a check, masen prints the first error, ending in `; saved`, and exits 125; the profile holds your text, and the next run prints the same error without `; saved`:

```
masen: /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml: mounts: "~/x": unknown mount mode "bogus" (use hide, ro, overlay, rw or dev); saved
```

A text over 1 MiB is not saved. masen prints the size error and the path of the editing copy, which stays, and exits 125:

```
masen: /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml: the profile is larger than 1048576 bytes. Fix: shorten the profile to 1 MiB or less; not saved, your text is in /tmp/masen-edit-1234567890/project-0123456789abcdef0123456789abcdef.yaml
```

**Saving.** A text that passes the checks is saved with one line, exit code 0, and no warning or summary:

```
saved /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml
```

The profile is replaced atomically and keeps its permissions. If the profile changed on the host while you were editing, masen does not overwrite it. It keeps your text and exits 125:

```
masen: /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml changed while you were editing; your text is in /tmp/masen-edit-1234567890/project-0123456789abcdef0123456789abcdef.yaml
```

Merge by hand, then remove that folder. This and a text over 1 MiB are the only cases where the editing folder stays (and after `kill -9`).

If the profile is in place but masen could not open or sync its folder, the profile may be lost in a crash. masen prints the folder and the error, and exits 125; your text is not kept. If the text also fails a check, the usual `; saved` line follows it:

```
masen: /home/you/.config/masen: input/output error; /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml saved, but may not survive a crash
```

**Signals.** While the editor runs, Ctrl-C and Ctrl-\ belong to the editor. `SIGTERM` and `SIGHUP` are passed to the editor, and masen then aborts: `masen: received SIGTERM; <path> not changed`, exit 125. A save in progress is never interrupted.

**Exit codes.** 0 after a save and when there are no changes; 125 for everything else, including every refusal. The output goes to stderr, like all of masen's output.

**Inside the sandbox.** The profile folder is not there unless you mount it, and then only `ro` or `overlay`. So `masen --edit` run inside the sandbox can't change your profiles: a save to a `ro` folder fails, and with `overlay` or no mount the profile stays in memory and is gone after the run.

### Running coding agents

These examples show what a profile for Claude Code, VS Code, git and the GitHub CLI needs. **Only the VS Code example was tried by hand; the others have not been run under masen yet.** Claude Code's is built from facts in its documentation as of 2026-12-09, and each lists below what is still unknown. Treat them as a starting point, start with `masen true`, and read the summary before every run. Don't take them as proof that the agent works under masen.

To use them, `cd` into the project folder and create its profile with `masen --import` (see [Creating a profile](#creating-a-profile)): from `templates/starter.yaml.tmpl`, which holds the same entries as the blocks below, or from a block saved as a `.yaml.tmpl` file.

- The program's installed files must be mounted, because the sandbox sees nothing else of your home folder. The paths below are examples: adapt them to where you installed the agent.
- Claude Code talks HTTPS to port 443 through the proxy variables masen sets, so a plain host name in `allow` is enough. The profile lists only the hosts a login and model requests need.
- The credentials file is rewritten when the agent refreshes its token. Mounted `rw`, refreshes are kept, but the file is readable and writable by the agent, and by any program it runs, which can send it to every allowed host. Mounted `overlay`, the agent can read it but refreshes are lost after the run, so you may have to log in again on the host.
- Alternative: do not mount the credentials file, and pass a token through `env` (the name goes in the profile, the value stays in your host environment). The token is then readable by the agent just the same; the summary shows its name highlighted.
- Log in on the host first. A browser login inside the sandbox redirects to a callback on the sandbox's own loopback, which your browser can't reach. If you must log in inside, use a device-code or pasted-code flow.

**Claude Code.** The profile of the project folder:

```yaml
mounts:
  ~/.local/share/claude: ro          # the installed program; adapt
  ~/.local/bin/claude: ro            # its launcher; adapt
  ~/.claude/.credentials.json: rw    # credentials; rw keeps refreshes, overlay loses them
  ~/.claude.json: overlay            # stops the theme and trust prompts; overlay: holds mcpServers
  ~/.claude/settings.json: overlay   # e.g. permissions.defaultMode; overlay: holds hooks
  ~/.claude/projects/-home-you-src-myproject: rw   # this folder's sessions and auto-memory; replace it for another folder, or import the template, which fills it in; must exist: mkdir -p it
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

The session line is the only one that depends on the folder: Claude names a folder's session folder after its path, with every character that isn't an ASCII letter or digit replaced by `-`. For another folder, replace it, or import the starter template there, which fills it in. masen doesn't create it, so `mkdir -p` it on the host first. The `claude` entrypoint sets `DISABLE_AUTOUPDATER=1`: Claude's updater can't replace the read-only program and would keep reporting "auto update failed". It is set in the command, not the profile, so on the host Claude Code keeps updating. The session folder also holds Claude's auto-memory, which later Claude sessions on the host load, so what the agent writes there reaches the host.

```sh
cd ~/src/myproject
masen true      # check the summary first
masen --entrypoint claude
```

Not verified, and therefore unknown: whether the agent needs other files; `overlay` is enough for the credentials and any other file; whether a login inside the sandbox works; whether every code path of the agent (MCP servers, plugin and update checks) honours the proxy variables.

**VS Code.** On a Wayland desktop, VS Code can run inside masen, with Claude Code's extension and `claude` in its terminal. All traffic then goes through the allowlist, and the editor sees only the project. The extension and `claude` talk over the sandbox's own loopback. Requirements: VS Code installed from the `.deb` or `.rpm` package (under `/usr`; Snap and Flatpak installs won't work), its extensions installed on the host, and Claude Code's part above. The profile of the project folder:

```yaml
mounts:
  /run/user/1000/wayland-0: ro       # the Wayland socket of your session; the template fills in your user id and $WAYLAND_DISPLAY
  ~/.config/Code: overlay            # VS Code writes logs and state here; ro fails at startup
  /usr/bin/xdg-open: hide            # a clicked link fails instead of starting a browser with an empty profile; delete on a host without it
  ~/.vscode/extensions: ro           # host extensions, Claude Code's included; install them on the host
  # /dev/dri/renderD128: dev         # optional GPU; without it Chromium draws in software
allow:
  - marketplace.visualstudio.com     # extension gallery
env:
  - WAYLAND_DISPLAY                  # the socket's name, as on the host
  - XDG_RUNTIME_DIR                  # the folder that holds it, as on the host
entrypoints:
  - name: vscode
    command: [env, VSCODE_CLI=1, DISABLE_AUTOUPDATER=1, /usr/share/code/code, --ozone-platform=wayland, --password-store=basic, .]
    description: VS Code on Wayland, with Claude Code's extension
```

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
- **Data.** The host's own files at their usual paths: `~/.config/Code` is `overlay` (`ro` fails at startup; what VS Code writes is gone after the run) and `~/.vscode/extensions` is `ro`. Settings and extensions installed inside the sandbox are not saved. The sandbox can read all of both, including every extension's `globalStorage`.
- **Network.** Only the hosts above. `update.code.visualstudio.com` is not allowed: VS Code can't update `/usr` from inside.
- **Expected noise.** Software rendering without `/dev/dri/renderD128`, no D-Bus messages, the refused update host, and missing host sign-ins that the desktop keyring holds (Claude Code's login is unaffected).
- **Not verified.** The GPU line, other distributions than Debian, and compositors other than GNOME Wayland.

The Wayland socket is a risk, see the [threat model](#threat-model-and-known-limitations).

**Git.** The profile of the project folder:

```yaml
mounts:
  ~/.gitconfig: ro                   # your identity and settings; some setups use ~/.config/git/config; adapt
allow:
  - github.com                       # git over HTTPS
```

```sh
cd ~/src/myproject
masen git status
```

Not verified, and therefore unknown: whether your setup needs more files (a credential helper, SSH keys for `git@` remotes, which this profile doesn't cover because it allows HTTPS only).

**GitHub CLI.** The profile of the project folder:

```yaml
mounts:
  ~/.config/gh/: ro                  # gh's settings and login; may hold the token
allow:
  - github.com                       # git over HTTPS
  - api.github.com                   # the GitHub API
env:
  # - GH_TOKEN                       # instead of mounting ~/.config/gh/
```

```sh
cd ~/src/myproject
masen gh pr list
```

`hosts.yml` in `~/.config/gh/` can hold your GitHub token in plain text, and this mount makes it readable inside the sandbox, by the agent and by any program it runs. The alternative is to leave the folder out and pass `GH_TOKEN` through `env` (the value stays in your host environment); the token is then readable just the same, but nothing else from the folder is.

Not verified, and therefore unknown: whether `gh` works with a read-only configuration folder (it may want to write to it), and whether every command honours the proxy variables.

After a run, look at the list of refused requests (see [Refused requests](#refused-requests)): a host the agent needs and you did not allow shows up there.

### Exit codes

| Code | Meaning |
|---|---|
| the program's own | The program ran and exited. |
| 128+N | The program was killed by signal N. |
| 126 | The program was found but cannot be executed. |
| 127 | The program was not found on the sandbox's `PATH`. |
| 125 | masen's own error: usage error, no entrypoint chosen, bad or unsafe profile, missing path, refused mount, unsafe current folder, replaceable executable, missing `bwrap`, or the sandbox could not be set up (bubblewrap's error output is shown). Also every `--edit` and `--import` outcome except a save or no changes, including a refusal and a declined question. |

`masen --edit` exits 0 after a save and when there are no changes, and 125 for everything else (see [Editing profiles](#editing-profiles)). `masen --import` exits 0 after a save and when you decline the unchanged text, and 125 for everything else (see [Creating a profile](#creating-a-profile)).

Because 125 is masen's, scripts can tell masen's errors from the program's. 125 can also come from the program itself; masen's own errors always print a `masen:` line on stderr first. In a run, `SIGINT`, `SIGTERM`, `SIGHUP` and `SIGQUIT` sent to masen are forwarded to the program. In the entrypoint menu they end masen by that signal (`SIGQUIT`: exit code 131). `--edit` and `--import` handle them as described in [Editing profiles](#editing-profiles) and [Creating a profile](#creating-a-profile).

The names `__init` and `__connect` are reserved for masen's internal roles inside the sandbox, so a program literally named `__init` or `__connect` cannot be started directly.

### Folders masen refuses to start in

The home folder and every folder above it, `/`, `/usr`, `/etc`, `/proc`, `/dev`, `/sys`, `/run` and `/tmp` itself. Work in a project folder below your home. (The check uses the physical path, symlinks resolved.)

## Profiles

A profile is one YAML file written by you under `~/.config/masen/`; change it with `masen --edit`. It holds mounts, the network allowlist and the names of environment variables to pass, and never holds secrets or values. A run only reads profiles; it never creates, changes or mounts them (only `--edit` writes one), and nothing of them is visible inside the sandbox unless you mount them (`ro` or `overlay` only).

- There is one profile per folder: `~/.config/masen/project-<hash>.yaml`, where `<hash>` is the first 32 hex characters of the SHA-256 of the current folder's absolute physical path. If that file does not exist, masen runs with the defaults (the current folder, no extra mounts, no network, no extra environment), and the summary prints the path it expected.
- `$HOME` must be absolute; `XDG_CONFIG_HOME` is not used.
- `masen --import` adds the first line `# masen profile for <folder>`, which names the folder the profile belongs to.
- To move a profile with its folder, run `masen true` in the new folder: it prints the expected path. Rename the file to that, then fix the first line and the Claude session line with `masen --edit`. Or import the template again in the new folder.

Format:

```yaml
mounts:                 # path -> mode; mode is hide | ro | overlay | rw | dev (ro if empty; dev for device nodes only)
  ~/go/pkg/mod: ro
  ~/.cache/go-build: overlay
  ~/.gitconfig: ro
  .env: hide            # relative paths are relative to the current folder
allow:                  # host names or IP literals, optional ":port"
  - proxy.golang.org
  - github.com
  - "github.com:22"
  - "[::1]:8080"
env:                    # names of host variables to pass in (values are never stored)
  - GOFLAGS
  - GIT_AUTHOR_NAME
entrypoints:            # optional named commands, see below
  - name: claude
    command: [env, DISABLE_AUTOUPDATER=1, claude]
    description: Claude Code without its updater
```

`entrypoints` is a list; each entry has these fields:

- `name` (required): letters, digits, `.`, `_` and `-`; unique in the list.
- `command` (required): a non-empty list of strings whose first element (the program) is not empty, with no NUL character in any element; later arguments may be empty. It runs without a shell, like `masen PROGRAM ARGS...`. There is no `env:` map: put fixed variables into the command, as in `[env, DISABLE_AUTOUPDATER=1, claude]`, so the profile still holds no values. `$(...)`, `~` and globs are not expanded.
- `description` (optional): a string.

A wrong entry is a profile error (125) that names its line, for example `line 4: entrypoint name "a" is listed twice`. It is checked on every run and when `--edit` or `--import` saves.

The file must be exactly one YAML document. These are errors, and masen does not start: unknown fields, an invalid mode, two mount entries for the same path (after expanding `~`, resolving relative paths and cleaning, so `~/x` and `/home/you/x` clash), the same path in the profile and on the command line, and an `env` entry naming a variable masen sets itself (`HOME`, `MASEN`, `HTTP_PROXY`, `HTTPS_PROXY`, `http_proxy`, `https_proxy`, `NO_PROXY`, `no_proxy`, `NODE_USE_ENV_PROXY`). A name under `env` that is not set on the host is skipped and shown as `(unset)` in the summary.

### Required permissions

Every refusal names the path and the fix. masen refuses a profile that:

- is a symlink (replace the symlink with a regular file),
- is not a regular file,
- has more than one hardlink (remove the extra hardlink),
- is not owned by you (`chown $USER ~/.config/masen/project-<hash>.yaml`),
- is writable by group or others (`chmod go-w ~/.config/masen/project-<hash>.yaml`),
- is larger than 1 MiB (shorten it to 1 MiB or less).

So mode 0644 or stricter (0600, 0640, ...) is accepted. Likewise `~/.config/masen`, `~/.config` and `$HOME` itself (those that exist) must be owned by you and not writable by group or others (`chmod go-w ~/.config/masen`, and so on). Folders above `$HOME` are not checked. With a umask of 002 you will need a one-time `chmod`.

masen also refuses to start when the profile folder `~/.config/masen/` (existing or not) overlaps the current folder or an `rw` mount, in either direction: for example `--mount ~/.config:rw`, `~/.config/masen/foo.yaml: rw`, or running from `~/.config`. Otherwise the program could write the configuration for its next run, or for other projects. Mount them `ro` or `overlay` instead if you must expose them.

## The sandbox

### Default view

| Path | What the program sees |
|---|---|
| the current folder | read-write; changes persist, `.git` included |
| `/usr`, `/etc` | read-only |
| `/bin`, `/sbin`, `/lib`, `/lib64`, `/lib32`, `/libx32` | as on the host (symlinks recreated, folders read-only) |
| sensitive files in `/etc` | hidden (empty): `/etc/environment`, `/etc/environment.d`, `/etc/machine-id`, `/etc/hostid`, `/etc/fstab`, `/etc/crypttab`, `/etc/subuid`, `/etc/subgid`, `/etc/ssh/ssh_host_*_key`, `/etc/NetworkManager/system-connections`, `/etc/wpa_supplicant` (only those that exist on the host) |
| `/tmp`, `/run` | private, in memory |
| `/dev`, `/proc` | a minimal `/dev`, the sandbox's own `/proc` |
| your home folder path | an empty, writable, in-memory folder, discarded after the run |
| `/run/masen/masen` | masen itself, read-only |

Everything else is invisible until you mount it. The program has its own user, PID, IPC, UTS, cgroup and network namespaces. Its environment is empty except `TERM`, `COLORTERM`, `LANG`, `LANGUAGE`, `LC_*`, `TZ`, `PATH`, `USER`, `LOGNAME`, `SHELL` and `NO_COLOR` (if set on the host), the variables you name under `env`, and the ones masen sets: `HOME`, `MASEN=1` (so programs can tell they run in masen), and the proxy variables (`HTTP_PROXY`, `HTTPS_PROXY`, `NO_PROXY`, `NODE_USE_ENV_PROXY=1` and lowercase forms). No host sockets (SSH agent, gpg-agent, D-Bus, X11/Wayland, Docker/Podman) are reachable unless you mount them; abstract Unix sockets belong to the host's network namespace and are unreachable too.

A run never creates files or folders on the host; only `masen --edit` writes, and only the profile you save (see [Editing profiles](#editing-profiles)). A configured path that does not exist is an error: `masen: mount "~/x": /home/you/x does not exist; create it, or fix the entry with masen --edit` for a profile entry, or `…; create it, or fix or drop this --mount` for `--mount`. A path written with a trailing `/` also gets `(mkdir -p DIR)`; files and sockets never do. Because the home folder is fresh and in memory, sessions, history and settings written there are lost after the run unless they live in an `rw` mount, and large writes there use RAM.

### Mounts

Other paths are visible only when mounted, at the same absolute path, from the profile or `--mount`. `~` expands to your home folder and relative paths are relative to the current folder. Modes, from least to most access:

| Mode | Effect |
|---|---|
| `hide` | an empty file or folder replaces the real one |
| `ro` | read-only (the default) |
| `overlay` | writable, but changes stay in memory and are discarded at exit (needs bubblewrap 0.11.0+, Linux 5.11+) |
| `rw` | read-write; changes reach the host |
| `dev` | a device node, usable; for device nodes only (see [Devices](#devices)) |

`overlay` works only on regular files and folders. masen refuses it for anything else, such as a FIFO, a socket or a device, before anything is opened, with the path, its type and the fix:

```
masen: mount "/home/you/pipe": overlay needs a regular file or a folder, and this is a FIFO; use ro, rw or hide
```

A nested path's mode overrides its parent's, for example `.env: hide` or `secrets/: hide` inside the read-write current folder. masen protects such nested paths against being renamed away. A mode never limits what a socket allows: even `ro`, the SSH agent still signs and the Docker socket still controls the host.

### Devices

A device node (a character or block device such as `/dev/ttyACM0`, `/dev/kvm` or `/dev/net/tun`) is unusable in the sandbox with every mode except `dev`, because bubblewrap mounts everything else `nodev`. `dev` is the mode for them, in a profile or on the command line:

```yaml
mounts:
  /dev/ttyACM0: dev     # a device node; must exist when masen starts
```

```sh
masen --mount /dev/ttyACM0:dev PROGRAM
```

- **One entry per device node.** `dev` on a folder is refused, so no single line grants every device below it: `mount "/dev/bus/usb": dev needs a device node, and this is a folder; add one entry per device, e.g. "/dev/bus/usb/NAME: dev"`. On a regular file or a socket it is refused too, with the fix "use ro, rw, overlay or hide". A symlink such as `/dev/serial/by-id/...` counts as the device it points to.
- **Other modes are refused on a device node,** with the fix naming `dev`: `mount "/dev/ttyACM0": a character device can only be mounted with dev; write "/dev/ttyACM0: dev"`. This is the same for `hide`, `ro`, `overlay` and `rw`.
- **Refused nodes.** The sandbox has its own `/dev`, and masen refuses mounts over its nodes: `/dev/null`, `/dev/zero`, `/dev/full`, `/dev/random`, `/dev/urandom`, `/dev/tty`, `/dev/console`, `/dev/core`, `/dev/stdin`, `/dev/stdout`, `/dev/stderr`, `/dev/ptmx`, and `/dev/fd`, `/dev/pts` and `/dev/shm` with everything below them. Other paths below `/dev` are allowed.
- **A mode does not limit a device.** There is no read-only device: whatever the device allows, the program can do. A block device exposes the whole disk or partition.
- **The device must exist when masen starts.** If it is re-enumerated afterwards (unplugged and plugged in again), the sandbox does not follow it.
- **Host permissions still decide.** The user and groups of your masen process (for example `dialout` for serial ports, `kvm`) decide whether the program may open the device. masen adds no groups and changes no permissions.
- **Devices inside a mounted folder stay unusable.** A folder mounted `ro` or `rw` that contains device nodes shows them, but they cannot be opened; mount each one with `dev`.
- **The summary** lists a `dev` entry highlighted with its type, `character device` or `block device`, and, when any is shown, one note: `dev: a mode does not limit a device; the program can read and write it as far as your permissions allow`, plus `a block device exposes the whole disk or partition` when one is a block device.
- Like other host-dependent checks, the `dev` rules run at the next run, not when `masen --edit` saves.

**Default paths.** An entry at a default path replaces the default, and the summary marks it "replaces default". The default paths are `$HOME`, the current folder, `/usr`, `/etc`, `/bin`, `/sbin`, `/lib`, `/lib64`, `/lib32`, `/libx32` and the hidden `/etc` entries. For example, `$HOME: ro` shows your real home folder read-only instead of the empty one; `.: ro` or `.: overlay` keeps the program from changing the current folder on the host; `/etc/machine-id: ro` un-hides that file. The checks on the current folder stay as strict when its mode is replaced.

**Refused paths.** masen refuses an entry at `/` itself, `/proc` and everything below it, `/dev` itself, `/tmp` and `/run` themselves, `/run/masen` and everything below it, and `/etc/ssh/ssh_config`, because it builds the sandbox on them. Paths below `/dev`, `/run` and `/tmp` are fine (for example `/dev/kvm`, or an agent socket under `/run/user/1000/`).

**Symlinks.** masen refuses a mount entry whose path, or a folder on the way to it, is a symlink inside the current folder or an `rw` mount, because the program could have planted it to expose another host path on the next run. masen resolves each path itself, link by link, and checks every link it meets on the way, including links inside a link's target and chains of links. So a path outside the project that leads through a link planted in the project is refused too. For example, with `~/trusted-alias` pointing to `project/planted`, which points to `~/private`:

```
masen: mount "/home/you/trusted-alias": /home/you/src/myproject/planted (reached through /home/you/trusted-alias) is a symlink to /home/you/private inside the writable folder /home/you/src/myproject; remove the symlink or mount the target path directly
```

A link that is part of the configured path itself is named without the "reached through" part. More than 40 links in a row are refused ("too many levels of symbolic links"). The error names the symlink and its target; remove the link or mount the target directly. Symlinks elsewhere work (a `~/.gitconfig` pointing into a dotfiles repository mounts fine, and exposes its target).

## Exposed ports

A program in the sandbox has only its own loopback, so a dev server it starts can't be reached from the host. An exposed port is opened on the host by masen, and every connection to it is passed into the sandbox, to the program listening there. Set them in the profile with `ports:` or for one run with `--port`; both can be used together:

```yaml
ports:
  - "3000"
  - "8080:3000"
```

```sh
masen --port 3000 npm run dev
```

Then open `http://localhost:3000` in the host browser.

An entry is `PORT`, `HOSTPORT:PORT` or `ADDRESS:HOSTPORT:PORT` and nothing else, with no empty part: `PORT` is where the program listens in the sandbox, `HOSTPORT` is the port opened on the host (the same as `PORT` when left out), and `ADDRESS` is the host address (`127.0.0.1` when left out; an IPv6 address is written in brackets). For example:

| Entry | Host | Sandbox |
|---|---|---|
| `3000` | `127.0.0.1:3000` | 3000 |
| `8080:3000` | `127.0.0.1:8080` | 3000 |
| `0.0.0.0:8080:3000` | all host addresses, port 8080 | 3000 |
| `[::1]:8080:3000` | `[::1]:8080` | 3000 |

Rules:

- Only TCP is exposed.
- **Quote every entry in YAML.** An unquoted `[::1]:8080:3000` starts a YAML list, and an unquoted `8080:3000` can be read as a number in some YAML versions.
- The default address is `127.0.0.1`. An address that is not loopback opens the program to everyone who can reach it, so the summary marks it `open to the network` and highlights it.
- The program must listen on the sandbox's `127.0.0.1`, `::1` or all addresses, on a port from 1024 up. masen tries `127.0.0.1` first, then `::1`. Ports below 1024 and port 3128 (masen's own relay) can't be exposed.
- Two entries can't use the same host address and port, whether they come from the profile, from `--port` or both.
- The ports are opened before the summary and closed when masen exits. They are fixed at start: a port the program opens later isn't exposed, and a host port can't be changed during the run.
- At most 256 connections are open at once, over all ports. A connection over the cap is closed at once and counted; after the run it is listed under [Refused requests](#refused-requests) as `- exposed ports  inbound connection dropped (over 256 open at once)`, with the count.
- A connection to a port where the program doesn't listen is closed at once.

The summary lists them under `Ports:`, as `127.0.0.1:3000 -> sandbox 3000  command line` (or `profile`), and `none` when there are none. A host port that is not loopback also gets `open to the network`.

Errors, all exit 125 before anything starts, each with its fix:

```
masen: port "x": "x" is not a port number; write PORT, HOSTPORT:PORT or ADDRESS:HOSTPORT:PORT, for example 3000, 8080:3000, 127.0.0.1:8080:3000 or [::1]:8080:3000
masen: port "::3000": not a port entry; write PORT, HOSTPORT:PORT or ADDRESS:HOSTPORT:PORT, for example 3000, 8080:3000, 127.0.0.1:8080:3000 or [::1]:8080:3000
masen: port "127.0.0.1:3000": "127.0.0.1" is not a port number; write PORT, HOSTPORT:PORT or ADDRESS:HOSTPORT:PORT, for example 3000, 8080:3000, 127.0.0.1:8080:3000 or [::1]:8080:3000
masen: port "localhost:8080:3000": "localhost" is not an IP address (write IPv6 in brackets); write PORT, HOSTPORT:PORT or ADDRESS:HOSTPORT:PORT, for example 3000, 8080:3000, 127.0.0.1:8080:3000 or [::1]:8080:3000
masen: port "70000": 70000 is not a port number from 1 to 65535
masen: port "80": programs in the sandbox cannot listen below 1024; let the program listen on 1024 or above and write HOSTPORT:PORT, for example 80:8080
masen: port "3128": sandbox port 3128 is taken by masen's relay; let the program listen on another port
masen: port "3000" (profile) and "0.0.0.0:3000:3000" (command line) both use host port 3000; remove one or choose another host port
masen: port "3000": cannot open 127.0.0.1:3000 on the host: address already in use; stop the program using it or choose another host port with HOSTPORT:3000
masen: port "192.0.2.1:3000:3000": cannot open 192.0.2.1:3000 on the host: cannot assign requested address; use an address this host has, or 0.0.0.0
masen: port "80:8080": cannot open 127.0.0.1:80 on the host: permission denied; choose a host port from 1024 up, for example 8080:8080
```

The duplicate message names the two entries as written, with where each came from (`profile` or `command line`).

## Network

The sandbox has only loopback and no DNS. The only way out is the host-side proxy, which masen reaches through a file descriptor (no file or socket is created). Programs must honour `HTTP_PROXY`/`HTTPS_PROXY` (masen sets them to `http://127.0.0.1:3128`) or use ssh; other clients get no network. Port 3128 on the sandbox's loopback is taken by masen's relay.

The allowlist (`allow:`) is matched by host name:

- `host` permits plain `http://` to port 80 and tunnels (`CONNECT`) to port 443.
- `host:port` permits tunnels and plain HTTP to that port. Any other port, for example SSH to `github.com:22`, needs its own `host:port` entry.
- Names are matched exactly and case-insensitively; there are no wildcards, and an allowed name never grants access to other names on the same IP addresses.
- An IP-literal entry matches only that address. IPv6 literals must be in brackets, with or without a port: `[::1]` or `[::1]:8080`. A bare `::1` is refused.
- Names not on the list are never resolved, so the proxy cannot carry DNS tunnelling. Plain HTTP is forwarded only to the checked host, always with that host as `Host`, whatever the program sent. HTTPS and SSH go through unchanged pass-through tunnels.
- **Internal addresses are refused:** loopback, link-local (including cloud metadata `169.254.169.254`), private, carrier-grade NAT, multicast, documentation and similar ranges, also when an allowed name resolves to one (DNS rebinding). The filter is lifted only by an IP-literal entry equal to that address. A host-name entry never lifts it, `localhost` included. To reach a service on the host's loopback, allow its address: `127.0.0.1:8080`, not `localhost:8080`.
- **Local-use NAT64 is refused for host names:** an address in `64:ff9b:1::/48` is refused when a host-name entry resolves to it, because the local network chooses how an IPv4 address is encoded in it, so masen can't tell which one it holds. An equal IP-literal entry still allows it. The well-known prefix `64:ff9b::/96` is allowed only when the IPv4 address inside it is allowed. A NAT64 prefix that your network chose itself can't be recognised at all (see [Threat model](#threat-model-and-known-limitations)).
- Hosts that resolve only through NSS modules (for example mDNS `.local` names) must be allowlisted as IP addresses.

### Refused requests

Nothing is printed during the run, so a terminal UI is not garbled. After the run, masen lists the requests the proxy refused: method, host and port, the reason, and `(xN)` for repeats. The list shows at most 100 entries, then `and N more` for the rest. The program itself gets a `403` with the reason. When the channel between the sandbox and masen refused connections from the sandbox (a descriptor that failed validation, or more than 256 open connections), the list has an extra entry `- control channel` with a count. Inbound connections to [exposed ports](#exposed-ports) that were dropped over the cap of 256 have their own entry, `- exposed ports`, with a count.

A request that was allowed but failed upstream (the name did not resolve, the connection failed) gets `502` and is **not** listed, because it was not refused.

### ssh and `known_hosts`

When the host has `/etc/ssh/ssh_config`, masen provides an in-memory copy of it with a `ProxyCommand` block on top and its `Include` lines dropped (each becomes a `# masen: dropped:` comment), so ssh, scp, rsync and git over SSH go through the proxy (the allowlist still needs a `host:22` entry). A `ProxyCommand` or `ProxyJump` in a `~/.ssh/config` you mount takes precedence. Without that file, ssh has no route out.

Settings from the host's drop-in files (`/etc/ssh/ssh_config.d/`) are therefore not used in the sandbox; if you need one, put it in a `~/.ssh/config` that you mount. An `Include` of a root-owned file in a mounted `~/.ssh/config` makes ssh fail with "Bad owner or permissions", because root-owned files appear as owned by `nobody` in the sandbox.

masen provides no host keys and does not change ssh's host-key settings. ssh reads `/etc/ssh/ssh_known_hosts` (part of the read-only `/etc`, if the host has it) and `~/.ssh/known_hosts`. The latter exists only if you mount it or `~/.ssh`. Mounted `ro`, ssh verifies known hosts and only warns that it cannot add new ones. With neither, ssh asks for confirmation on the terminal, and the answer is stored in the in-memory home and lost after the run. Without a terminal, the connection fails, which is safe.

## Terminal sessions

When any of stdin, stdout or stderr is a terminal, masen allocates a new pseudo-terminal and gives the program its slave side as its controlling terminal; the program runs as its foreground process group. So `/dev/tty`, password prompts and job control work. The host terminal itself never enters the sandbox, so `TIOCSTI` input injection reaches only the sandbox's own terminal. Window size changes are copied. When the program exits, masen waits briefly, discards pending input (answers to escape-sequence queries and anything typed ahead, so none reaches your shell) and restores the terminal. Pipes and files are passed through unchanged.

## Threat model and known limitations

**What masen protects:** the host filesystem outside the current folder, system folders and mounts; host copies of `hide`, `ro` and `overlay` paths; the masen configuration; the masen and bubblewrap binaries used for the next run; host environment, sockets and services unless passed or mounted; internal network services unless allowed, including against DNS rebinding; egress to anything not allowlisted, including DNS tunnelling and other hosts sharing an allowed IP for plain HTTP.

**What masen does not protect:**

- **Anything you mount or pass.** Mounting `$HOME`, `~/.ssh`, credentials, a socket or a device (`dev`; a block device exposes the whole disk or partition) exposes it. See [Devices](#devices).
- **Copies of hidden content.** `hide` hides the path only; copies elsewhere (git history, backups, editor swap files) stay readable.
- **Links.** A hardlink in the current folder or a mount exposes its target's content; a mounted symlink exposes its target; a symlink the program creates in the current folder or an `rw` mount is followed by host tools after the run.
- **Exposed ports.** Everyone who can reach the host address and port talks to the program in the sandbox; with an address that is not loopback, that is everyone on the network, and even on loopback it is every user and program on the host. A page served from the sandbox and opened in the host browser runs with the browser's network access and can reach whatever the browser can, so open it in a separate browser profile.
- **The Wayland socket (VS Code in the sandbox).** A program with the socket can open windows and read the clipboard while it has focus. On compositors that offer screen-capture or virtual-keyboard protocols to every app (wlroots-based ones such as sway), it can also see the screen and type into other windows.
- **Anything in the current folder** can be read, changed or deleted. Commit or back up first.
- **Code in the current folder that later runs on the host:** git hooks (also in submodules), `.git/config` settings such as `core.hooksPath` or `core.fsmonitor`, `.envrc`, build files (`Makefile`, `package.json` scripts), editor tasks. Review the changes (`git diff`, plus `.git/hooks/` and `.git/config`, which `git diff` does not show) before running anything in the project on the host. The same goes for anything mounted `rw`.
- **The configuration, if you mount it.** Mounting `~/.config/masen/` (or `~/.config`, or `$HOME`) `ro` or `overlay` makes your profiles readable inside. `rw` is refused. `masen --edit` inside the sandbox can't change the host's profiles: with a `ro` folder the save fails, and with `overlay` or no mount it stays in memory.
- **The starter template's `GitHub CLI` part (and the README example with the same entries).** It mounts `~/.config/gh/`, whose `hosts.yml` may hold your GitHub token in plain text; the sandboxed program can read it and send it to every allowed host.
- **A moved folder.** Moving or renaming a folder leaves its profile behind: the new path has none, and the old file stays under its old name. Move it by hand (see [Profiles](#profiles)) or import the template again.
- **Imported text.** Whoever controls a template decides what it grants. masen shows the text in the editor and doesn't judge it. A template that writes out another project's Claude session folder gives this folder's agent `rw` access to that project's sessions and auto-memory.
- **Terminal escape sequences.** The program's output reaches your terminal unchanged. Depending on the emulator it can write to the clipboard (OSC 52), set the window title, show misleading hyperlinks (OSC 8), trigger notifications or exploit emulator bugs. **Disable OSC 52 clipboard writes in your terminal if you can.** masen does not filter output in v1.
- **Data sent to allowlisted hosts.** An allowed host or tunnel can carry any data out.
- **Domain fronting.** Inside a tunnel to an allowed host the program can address another site served by the same front end; masen does not look inside tunnels.
- **A NAT64 prefix chosen by the network.** On a network whose NAT64 uses an operator-chosen prefix, an allowed name can resolve to an address that the translator maps to an internal IPv4 address; masen recognises only the well-known prefix and refuses the local-use one. The name must still be allowlisted.
- **Bugs in masen's own proxy and relay**, which run on the host with your rights.
- Readable files in `/etc` outside the hidden list.
- Kernel and bubblewrap vulnerabilities; bubblewrap is not a VM.

**Known limitations:**

- Only programs that honour `HTTP_PROXY`/`HTTPS_PROXY`, or use ssh, get network. curl and git over HTTPS are verified; pip, npm, go, Node `fetch` and Claude Code are expected to work but not yet verified.
- Agents that need credentials work only if you mount them, which makes them readable inside.
- Toolchains, caches and everything outside the default folders are invisible until mounted.
- Port 3128 can't be exposed, and exposed ports are fixed at start (see [Exposed ports](#exposed-ports)).
- Devices must exist when masen starts; a device plugged in later, or one that reappears under another name (e.g. a board re-enumerating while being flashed), is not in the sandbox. Access still needs the host permissions or group (e.g. `dialout`); masen adds none. See [Devices](#devices).
- `git commit` needs an identity: mount `~/.gitconfig` `ro`, or pass `GIT_AUTHOR_*`/`GIT_COMMITTER_*` through `env`.
- `${masen.*}` variables are expanded only by `--import`; typed with `--edit`, they stay literal text.
- Profiles are not shared or versioned with the project.
- masen does not run directly in the home folder, and not from inside the folder it sandboxes.
- No resource limits (CPU, memory, disk, processes).
- Linux only.

## Development

Architecture and testing scopes are in [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md); the vision is in [`docs/VISION.md`](docs/VISION.md).

```sh
test -z "$(gofmt -l .)" && go vet ./... && go vet -tags integration ./... && go vet -tags e2e ./...   # lint
go test ./...                          # unit
go test -tags integration ./...        # integration
go test -tags e2e -count=1 ./e2e/...   # end-to-end (needs bwrap)
```

## License

See [LICENSE](LICENSE).
