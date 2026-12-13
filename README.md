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
masen [--mount PATH[:MODE]]... [--dry-run] PROGRAM [ARGS...]
masen --init
masen --create
masen --edit
```

| Option | Meaning |
|---|---|
| `--mount PATH[:MODE]` | Add a mount for this run only; repeatable. `MODE` is `hide`, `ro` (the default), `overlay`, `rw` or `dev` (device nodes only). Same checks as profile mounts. |
| `--dry-run` | Run every check and refusal exactly as for a real run, print the warning, the summary and the `bwrap` command line, and exit 0 without starting anything. |
| `--init` | Create the current folder's profile in your editor, from a starter or a clone of another folder's profile; see [Creating and editing profiles](#creating-and-editing-profiles). Takes no other option. |
| `--create` | Write the empty profile template and print its path; no terminal needed. Takes no other option. |
| `--edit` | Edit the current folder's existing profile in your editor. Takes no other option. |
| `-h`, `--help` | Show usage, exit 0. |

`--init`, `--create` and `--edit` take no other option: with `--mount`, `--dry-run`, another of the three or a program, it is a usage error (125).

Parsing stops at the first argument that is not an option, so everything after `PROGRAM` goes to it unchanged. Only mounts have a command-line form; the allowlist and environment variables are set only in the profile, so network and environment access is always written down.

All of masen's own output (warning, summary, refusals, errors, the `--dry-run` command line) goes to stderr, so the program's stdout stays clean. Output is coloured on a terminal and respects `NO_COLOR`. Strings that come from the sandbox or the profile are printed escaped.

Example:

```sh
cd ~/src/myproject
masen --mount ~/notes:ro --dry-run go build ./...   # check everything, print the summary, start nothing
masen go build ./...                                # run under this folder's profile
masen --init                                        # create this folder's profile
```

Without a profile file for the current folder, masen runs with the defaults, and the summary starts with `Profile: none for this folder, using the defaults; masen --init (or masen --create) creates <path>`, so you can see where the profile goes. With one, the line is `Profile: <path> (profileId <id>)`. See [Creating and editing profiles](#creating-and-editing-profiles).

The `--dry-run` summary looks like this (shortened):

```
DO NOT MOUNT SENSITIVE DATA YOU DON'T WANT TO SHARE WITH THE AGENT. DO NOT MOUNT FOLDERS WITH LINKS TO SENSITIVE DATA.

Profile: /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml (profileId /home/you/src/myproject)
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
Network:
  proxy.golang.org
  github.com
  github.com:22
  [::1]:8080
Environment (names only):
  GOFLAGS, HOME, HTTPS_PROXY, ..., GITHUB_TOKEN (unset)
bwrap --unshare-all --die-with-parent --new-session --clearenv ...
```

`rw` mounts and sockets are highlighted, and so are environment names that look secret (`*TOKEN*`, `*SECRET*`, `*PASSWORD*`, `*KEY*`, `*CREDENTIAL*`). Read the summary every time.

### Creating and editing profiles

Three commands write profiles, and only they do: `masen --init` creates the current folder's profile in your editor, `masen --create` writes the empty template without one, and `masen --edit` changes an existing profile. All three work on the current folder's `project-<hash>.yaml` (see [Profiles](#profiles); the physical path is used), take no other option (usage error, 125), and refuse the folders and files a run refuses (see [Required permissions](#required-permissions) and [Folders masen refuses to start in](#folders-masen-refuses-to-start-in)): the message is the same, the exit code is 125 and no editor starts. None needs `bwrap`.

```sh
cd ~/src/myproject
masen --init                       # create this folder's profile
masen --edit                       # change it later
VISUAL="code --wait" masen --edit
$EDITOR "$(masen --create)"        # no terminal needed for --create
```

**`masen --init`.** It needs a terminal on stdin and on stderr. Without one it prints `masen: --init needs a terminal; <path> not changed` and exits 125; use `masen --create` in scripts. If the profile already exists, masen first asks:

```
/home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml already exists and will be overwritten. Continue? [y/N]
```

Only `y` or `yes` goes on. Anything else prints `<path> not changed` and exits 125. The old file is replaced only when you save a valid profile; if the editor fails or you cancel, it stays as it was.

masen then looks at the profiles of other folders (only `project-*.yaml` files). A profile that fails masen's checks or has no `profileId` is left out, and masen says so:

```
masen: not offered for cloning (fails masen's checks or has no profileId): project-0123456789abcdef0123456789abcdef.yaml
```

When at least one profile can be cloned, masen asks `Clone existing? [y/n]`. `y`, `yes`, `n` and `no` are accepted in any case. Anything else, and the end of input, prints `masen: cancelled; <path> not changed` and exits 125. Without a profile to clone there is no question and you get the starter menu.

*Cloning.* `y` shows a list with one row per `profileId`, sorted; when several profiles share an id, the file name is added to the rows:

```
masen: new profile /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml
Clone (arrows move, Enter picks, Esc cancels):
> /home/you/src/other
  /home/you/src/third
```

Up and Down move, Enter picks, and Esc cancels. masen prints `masen: cloning <profileId>` and opens the editor on the other profile's text with these changes only: `profileId` becomes `<original id>-<this folder>`, and a few comment lines are added at the top (the header and a note about the clone). Every other line is unchanged, so check the folder-specific ones before you save: for example Claude's session line (`~/.claude/projects/...`) still points to the source folder, and an `rw` line there gives this folder's program the source project's sessions and auto-memory. If the list is taller than the window, it looks garbled while the keys still work: enlarge the window, or keep fewer profiles.

*The starter menu.* Without a clone, masen shows the built-in starting profiles:

```
masen: new profile /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml
Start from (arrows move, Space selects, Enter confirms, Esc cancels):
> [ ] Claude  Claude Code (unverified)
  [ ] Codex  Codex CLI (unverified)
  [ ] Git  git (unverified)
  [ ] GitHub CLI  gh (unverified)
```

Up and Down move, Space selects or unselects a row, and Enter confirms. Esc, Ctrl-C, Ctrl-\, Ctrl-D and the end of input cancel. The menu is replaced by one line, for example `masen: starting from Claude`; Enter with nothing selected gives the empty template (`masen: starting from the empty template`). Keys typed while a menu is open are discarded when it closes, so they do not reach the editor or a later question.

The editor then opens on the merged text of the selected starters: one block per starter in each of `mounts`, `allow` and `env`, headed by the starter's name; an entry that a later starter repeats is written as a comment ending in `(listed under <first starter>)`; a header that says `UNVERIFIED` (the starters have not been tried under masen); and the note `adapt` on every line that depends on your installation (install paths, version numbers), which you must change to match your machine. For `Claude` and `Codex` together, the text starts like this:

```
# masen profile for /home/you/src/myproject
# (the file name is a hash of that folder's path)
#
# Started from the built-in profiles Claude (Claude Code) and Codex (Codex CLI).
# UNVERIFIED: Claude and Codex have not been tried under masen yet.
# Check every line, start with --dry-run and read the summary.
# Lines marked "adapt" depend on your installation (paths, versions):
# change them to match your machine before the first run.
#
mounts:
  # Claude (Claude Code)
  ~/.local/share/claude: ro          # the installed program; adapt
```

The entries are those of the examples in [Running coding agents](#running-coding-agents). The empty template is commented out throughout, so a profile saved from it grants only the defaults; saving it unchanged creates the profile without a question.

If the text came from a clone or from starters and you save it unchanged, masen asks first, because the entries may need your changes:

```
save it unchanged? [y/N]
```

`y` or `yes` saves it with the usual checks. Anything else, or the end of input, prints `masen: no changes, <path> not saved`, exits 0 and creates nothing.

*Cancelling.* Esc (or Ctrl-C, Ctrl-\, Ctrl-D) in a menu prints `masen: cancelled; <path> not changed`, exits 125 and creates nothing. If masen is killed with `SIGKILL` during a menu, the terminal may stay in raw mode: run `reset`.

**`masen --create`.** It writes only the empty template (with `profileId`) as the current folder's profile and prints only the path on stdout, so `$EDITOR "$(masen --create)"` works. It needs no terminal and takes no other option. It never overwrites: for an existing profile it prints the following and exits 125.

```
masen: /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml already exists; edit it with masen --edit, or overwrite it with masen --init
```

The file gets mode 0600, and missing folders up to `~/.config/masen/` get 0700. Other failures print `masen: <reason>` and exit 125; the exit code is 0 only when the profile was written.

**`masen --edit`.** It edits the current folder's existing profile; it never creates one. Without a profile it prints the following and exits 125:

```
masen: no profile for /home/you/src/myproject; run masen --init
```

It applies the same file and folder checks as a run, so it no longer works in the folders masen refuses to run in (it used to). An existing profile is opened even when its content is invalid, so you can fix it. If you remove the `profileId` line, the save fails with the `profileId is missing` error and masen asks `edit again?` like for any other invalid text.

**The editor.** masen uses `$VISUAL`, else `$EDITOR`, else `vi`; blank values are skipped. The value is split on white space and no shell is involved, so `VISUAL="code --wait"` works, while quotes and `$` mean nothing. An editor path that contains a space needs a wrapper script or a symlink. The path of the editing copy is added as the last argument. The editor runs on the host, outside the sandbox, with masen's terminal and environment. If it is not found:

```
masen: editor "hx" (from $EDITOR) not found: install it or set VISUAL or EDITOR
```

**The editing copy.** You never edit the profile itself. masen writes a copy (same file name, mode 0600) into a private 0700 folder under `$TMPDIR` (or `/tmp`, so one of them must be writable), and removes the folder when it exits. For `--edit` the copy holds the profile's bytes; for `--init` it holds the clone, the starters' text or the template.

**After the editor.** If the editor exits with a non-zero status or is killed by a signal, masen stops, as `git commit` does: nothing is saved, there is no offer to edit again, and the exit code is 125.

```
masen: editor exited with status 1; /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml not changed
```

If you did not change the text, nothing is written, not even for a new profile (so `:q` on a new profile creates nothing), and the exit code is 0:

```
masen: no changes, /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml not saved
```

If the text came from starting profiles and you save it unchanged, masen asks first, because the entries are unverified and may need your changes:

```
save it unchanged? [y/N]
```

`y` or `yes` saves it with the usual checks. Anything else, or the end of input, prints `masen: no changes, <path> not saved`, exits 0 and creates nothing. The empty template and an existing profile never ask.

**Checks on save.** masen checks what it can without the run's folder: the profile format (one document, unknown fields, modes, `allow` entries, bare IPv6, `env` names, the 1 MiB limit), `~user` paths, two entries for the same path after expanding `~` and cleaning, mount paths masen refuses (absolute and `~` paths; see [Mounts](#mounts)), and `env` names masen sets itself. The checks that depend on the folder or the host are left to the run: missing paths, symlinks, sockets, the overlap with the profile folder, refused folders and executables. A relative path is not compared with an absolute one.

If the text is invalid, masen prints the error and asks:

```
masen: /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml: mounts: mode "bogus" of "~/x" is not one of hide, ro, overlay, rw, dev
edit again? [y/N]
```

`y` or `yes` reopens the editor on your text. Anything else, or the end of input, prints `<path> not changed`, exits 125 and leaves the profile as it was; a new profile is not created.

**Saving.** A valid text is saved with one line, exit code 0, and no warning or summary:

```
saved /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml
```

A new profile gets mode 0600, and missing folders up to `~/.config/masen/` get 0700. An existing profile is replaced atomically and keeps its permissions. If the profile changed on the host while you were editing, masen does not overwrite it. It keeps your text and exits 125:

```
masen: /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml changed while you were editing; your text is in /tmp/masen-edit-1234567890/project-0123456789abcdef0123456789abcdef.yaml
```

Merge by hand, then remove that folder. This is the only case where the editing folder stays (and after `kill -9`).

**Signals.** While the editor runs, Ctrl-C and Ctrl-\ belong to the editor. `SIGTERM` and `SIGHUP` are passed to the editor, and masen then aborts: `masen: received SIGTERM; <path> not changed`, exit 125. At the `edit again?` and `save it unchanged?` prompts any of the four aborts at once the same way. A save in progress is never interrupted. During the menu the terminal is raw, so Ctrl-C and Ctrl-\ are keys that cancel it (exit 125, see above); a signal from elsewhere (`kill`, a `SIGHUP` from a closed terminal) ends the menu with `masen: received SIGHUP; <path> not changed`, exit 125, and nothing is created. If masen is killed with `SIGKILL` during the menu, the terminal may stay in raw mode: run `reset`.

**Exit codes.** For `--init` and `--edit`: 0 after a save and when there are no changes (also when you decline `save it unchanged?`); 125 for everything else, including every refusal and cancel. `--create` exits 0 after writing the profile and 125 otherwise. The output of all three goes to stderr, like all of masen's output, except the path `--create` prints on stdout.

**Inside the sandbox.** The profile folder is not there unless you mount it, and then only `ro` or `overlay`. So `masen --init` or `masen --edit` run inside the sandbox can't change your profiles: a save to a `ro` folder fails, and with `overlay` or no mount the profile stays in memory and is gone after the run.

### Running coding agents

These examples show what a profile for Claude Code, Codex, git and the GitHub CLI needs. **None has been run under masen yet.** Each is built from facts in the agent's documentation (Claude Code) or source code (Codex) as of 2026-12-09, and each lists below what is still unknown. Treat them as a starting point, start with `--dry-run`, and read the summary before every run. Don't take them as proof that the agent works under masen.

The built-in starting profiles `Claude`, `Codex`, `Git` and `GitHub CLI` hold the same entries, and `masen --init` offers them when you create a profile (see [Creating and editing profiles](#creating-and-editing-profiles)). All are marked unverified, like the examples. In each case below, `cd` into the project folder, run `masen --init` and pick the starter, or save the block as that folder's profile.

What both have in common:

- The agent's installed program must be mounted, because the sandbox sees nothing else of your home folder. The paths below are examples: adapt them to where you installed the agent.
- Both agents talk HTTPS to port 443 through the proxy variables masen sets, so a plain host name in `allow` is enough. The profiles list only the hosts a login and model requests need.
- The credentials file is rewritten when the agent refreshes its token. Mounted `rw`, refreshes are kept, but the file is readable and writable by the agent, and by any program it runs, which can send it to every allowed host. Mounted `overlay`, the agent can read it but refreshes are lost after the run, so you may have to log in again on the host.
- Alternative: do not mount the credentials file, and pass a token through `env` (the name goes in the profile, the value stays in your host environment). The token is then readable by the agent just the same; the summary shows its name highlighted.
- Log in on the host first. A browser login inside the sandbox redirects to a callback on the sandbox's own loopback, which your browser can't reach. If you must log in inside, use a device-code or pasted-code flow.

**Claude Code.** The profile of the project folder:

```yaml
profileId: "/home/you/src/myproject"
mounts:
  ~/.local/share/claude: ro          # the installed program; adapt
  ~/.local/bin/claude: ro            # its launcher; adapt
  ~/.claude/.credentials.json: rw    # or overlay: see the trade-off above
  ~/.claude.json: overlay            # stops the theme and trust prompts; overlay: holds mcpServers
  ~/.claude/settings.json: overlay   # e.g. permissions.defaultMode; overlay: holds hooks
  ~/.claude/projects/-home-you-src-myproject: rw   # this folder's sessions; replace it for another folder; must exist: mkdir -p it
allow:
  - api.anthropic.com                # model requests
  - platform.claude.com              # token exchange and refresh
  - claude.ai                        # account authentication
env:
  - CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC   # optional: turns off updater, telemetry and the like
  # - CLAUDE_CODE_OAUTH_TOKEN        # instead of the credentials file (from `claude setup-token`)
  # - ANTHROPIC_API_KEY              # or an API key, instead of the credentials file
```

The session line is the only one that depends on the folder: Claude names a folder's session folder after its path, with every character that isn't an ASCII letter or digit replaced by `-`. For another folder, replace it: `--init` writes the right one for the folder it runs in, while a clone keeps the source folder's line. masen doesn't create it, so `mkdir -p` it on the host first. Claude's updater fails inside the sandbox, which is expected. The session folder also holds Claude's auto-memory, which later Claude sessions on the host load, so what the agent writes there reaches the host.

```sh
cd ~/src/myproject
masen --dry-run claude
masen claude
```

Not verified, and therefore unknown: whether the agent needs other files; `overlay` is enough for the credentials and any other file; whether a login inside the sandbox works; whether every code path of the agent (MCP servers, plugin and update checks) honours the proxy variables.

**Codex.** The profile of the project folder:

```yaml
profileId: "/home/you/src/myproject"
mounts:
  ~/.nvm/versions/node/v24.0.0: ro   # example: the Node.js and the npm prefix that hold codex; adapt
  ~/.codex/auth.json: rw             # or overlay: see the trade-off above
allow:
  - api.openai.com                   # API key login
  - chatgpt.com                      # model requests with a ChatGPT login
  - auth.openai.com                  # login, token refresh and revocation
env:
  # - OPENAI_API_KEY                 # instead of the credentials file
```

```sh
cd ~/src/myproject
masen --dry-run codex
masen codex
```

For a login without a browser callback, run `codex login --device-auth` on the host. Node's own `fetch` honours the proxy variables only from Node 24.0.0 (and 22.21.0).

Not verified, and therefore unknown: whether the agent needs other files; whether `overlay` is enough for `auth.json`; whether a login inside the sandbox works; whether Codex's own Linux sandbox can start inside masen's (it needs namespaces or Landlock inside bubblewrap's user namespace), or has to be turned off; whether every code path (the responses WebSocket, MCP servers, web search) honours the proxy variables.

**Git.** The profile of the project folder:

```yaml
profileId: "/home/you/src/myproject"
mounts:
  ~/.gitconfig: ro                   # your identity and settings; some setups use ~/.config/git/config; adapt
allow:
  - github.com                       # git over HTTPS
```

```sh
cd ~/src/myproject
masen --dry-run git status
```

Not verified, and therefore unknown: whether your setup needs more files (a credential helper, SSH keys for `git@` remotes, which this profile doesn't cover because it allows HTTPS only).

**GitHub CLI.** The profile of the project folder:

```yaml
profileId: "/home/you/src/myproject"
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
masen --dry-run gh pr list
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
| 125 | masen's own error: usage error, bad or unsafe profile, missing path, refused mount, unsafe current folder, replaceable executable, missing `bwrap`, or the sandbox could not be set up (bubblewrap's error output is shown). Also every `--init`, `--create` and `--edit` outcome except a save, a written profile or no changes, including a refusal, a declined question and a cancelled menu. |

`masen --init` and `masen --edit` exit 0 after a save and when there are no changes (also when you decline `save it unchanged?`), and 125 for everything else; `masen --create` exits 0 after writing the profile (see [Creating and editing profiles](#creating-and-editing-profiles)).

Because 125 is masen's, scripts can tell masen's errors from the program's. In a run, `SIGINT`, `SIGTERM`, `SIGHUP` and `SIGQUIT` sent to masen are forwarded to the program. `--init` and `--edit` handle them as described in [Creating and editing profiles](#creating-and-editing-profiles).

The names `__init` and `__connect` are reserved for masen's internal roles inside the sandbox, so a program literally named `__init` or `__connect` cannot be started directly.

### Folders masen refuses to start in

The home folder and every folder above it, `/`, `/usr`, `/etc`, `/proc`, `/dev`, `/sys`, `/run` and `/tmp` itself. Work in a project folder below your home. (The check uses the physical path, symlinks resolved.)

## Profiles

A profile is one YAML file written by you under `~/.config/masen/`; create it with `masen --init` or `masen --create` and change it with `masen --edit`. It holds mounts, the network allowlist and the names of environment variables to pass, and never holds secrets or values. A run only reads profiles; it never creates, changes or mounts them (only `--init`, `--create` and `--edit` write one), and nothing of them is visible inside the sandbox unless you mount them (`ro` or `overlay` only).

- There is one profile per folder: `~/.config/masen/project-<hash>.yaml`, where `<hash>` is the first 32 hex characters of the SHA-256 of the current folder's absolute physical path. If that file does not exist, masen runs with the defaults (the current folder, no extra mounts, no network, no extra environment), and the summary prints the path it expected.
- `profileId` is required, on one line (`profileId: "/home/you/src/myproject"`). It is free text that names the profile in the summary and in the clone list of `masen --init`; it may repeat. Without it masen refuses to start (`the profile has no profileId`) and names the fix: `add profileId: "<folder>" to <path>`.
- `$HOME` must be absolute; `XDG_CONFIG_HOME` is not used.

Format:

```yaml
profileId: "/home/you/src/myproject"   # required, one line, free text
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
```

**Migration note.** Older masen versions used profiles without `profileId` and named profiles.

- Existing `project-<hash>.yaml` profiles need a `profileId` line added; the refusal names the fix.
- `--profile` and named profiles are gone. Old named profiles (`NAME.yaml`) are no longer read and are not offered for cloning: copy their content into the folder's profile by hand if you want it.
- A moved or renamed folder has a new `<hash>`, so it needs `masen --init` again; cloning the old profile is quick.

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

A run never creates files or folders on the host; only `masen --init`, `masen --create` and `masen --edit` write, and only the profile you save (see [Creating and editing profiles](#creating-and-editing-profiles)). A configured path that does not exist is an error. Because the home folder is fresh and in memory, sessions, history and settings written there are lost after the run unless they live in an `rw` mount, and large writes there use RAM.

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
- Like other host-dependent checks, the `dev` rules run at the next run (and for `--dry-run`), not when `masen --init` or `masen --edit` saves.

**Default paths.** An entry at a default path replaces the default, and the summary marks it "replaces default". The default paths are `$HOME`, the current folder, `/usr`, `/etc`, `/bin`, `/sbin`, `/lib`, `/lib64`, `/lib32`, `/libx32` and the hidden `/etc` entries. For example, `$HOME: ro` shows your real home folder read-only instead of the empty one; `.: ro` or `.: overlay` keeps the program from changing the current folder on the host; `/etc/machine-id: ro` un-hides that file. The checks on the current folder stay as strict when its mode is replaced.

**Refused paths.** masen refuses an entry at `/` itself, `/proc` and everything below it, `/dev` itself, `/tmp` and `/run` themselves, `/run/masen` and everything below it, and `/etc/ssh/ssh_config`, because it builds the sandbox on them. Paths below `/dev`, `/run` and `/tmp` are fine (for example `/dev/kvm`, or an agent socket under `/run/user/1000/`).

**Symlinks.** masen refuses a mount entry whose path, or a folder on the way to it, is a symlink inside the current folder or an `rw` mount, because the program could have planted it to expose another host path on the next run. masen resolves each path itself, link by link, and checks every link it meets on the way, including links inside a link's target and chains of links. So a path outside the project that leads through a link planted in the project is refused too. For example, with `~/trusted-alias` pointing to `project/planted`, which points to `~/private`:

```
masen: mount "/home/you/trusted-alias": /home/you/src/myproject/planted (reached through /home/you/trusted-alias) is a symlink to /home/you/private inside the writable folder /home/you/src/myproject; remove the symlink or mount the target path directly
```

A link that is part of the configured path itself is named without the "reached through" part. More than 40 links in a row are refused ("too many levels of symbolic links"). The error names the symlink and its target; remove the link or mount the target directly. Symlinks elsewhere work (a `~/.gitconfig` pointing into a dotfiles repository mounts fine, and exposes its target).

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

Nothing is printed during the run, so a terminal UI is not garbled. After the run, masen lists the requests the proxy refused: method, host and port, the reason, and `(xN)` for repeats. The list shows at most 100 entries, then `and N more` for the rest. The program itself gets a `403` with the reason. When the channel between the sandbox and masen refused connections from the sandbox (a descriptor that failed validation, or more than 256 open connections), the list has an extra entry `- control channel` with a count.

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
- **Anything in the current folder** can be read, changed or deleted. Commit or back up first.
- **Code in the current folder that later runs on the host:** git hooks (also in submodules), `.git/config` settings such as `core.hooksPath` or `core.fsmonitor`, `.envrc`, build files (`Makefile`, `package.json` scripts), editor tasks. Review the changes (`git diff`, plus `.git/hooks/` and `.git/config`, which `git diff` does not show) before running anything in the project on the host. The same goes for anything mounted `rw`.
- **The configuration, if you mount it.** Mounting `~/.config/masen/` (or `~/.config`, or `$HOME`) `ro` or `overlay` makes your profiles readable inside. `rw` is refused. `masen --init` and `masen --edit` inside the sandbox can't change the host's profiles: with a `ro` folder the save fails, and with `overlay` or no mount it stays in memory.
- **The `GitHub CLI` starter's token.** It mounts `~/.config/gh/hosts.yml`'s folder, which may hold your GitHub token in plain text; the sandboxed program can read it and send it to every allowed host.
- **A cloned `Claude` session line.** A clone keeps the source folder's `~/.claude/projects/...: rw` line, which gives the new folder's agent `rw` access to the source project's sessions and auto-memory. Check it before saving.
- **A moved folder.** Moving or renaming a folder leaves its profile behind: the new path has none, and the old file stays under its old name.
- **Profiles of refused folders.** A profile written for a folder masen refuses (for example the home folder) by an older `--edit` no longer opens with `--edit`.
- **Terminal escape sequences.** The program's output reaches your terminal unchanged. Depending on the emulator it can write to the clipboard (OSC 52), set the window title, show misleading hyperlinks (OSC 8), trigger notifications or exploit emulator bugs. **Disable OSC 52 clipboard writes in your terminal if you can.** masen does not filter output in v1.
- **Data sent to allowlisted hosts.** An allowed host or tunnel can carry any data out.
- **Domain fronting.** Inside a tunnel to an allowed host the program can address another site served by the same front end; masen does not look inside tunnels.
- **A NAT64 prefix chosen by the network.** On a network whose NAT64 uses an operator-chosen prefix, an allowed name can resolve to an address that the translator maps to an internal IPv4 address; masen recognises only the well-known prefix and refuses the local-use one. The name must still be allowlisted.
- **Bugs in masen's own proxy and relay**, which run on the host with your rights.
- Readable files in `/etc` outside the hidden list.
- Kernel and bubblewrap vulnerabilities; bubblewrap is not a VM.

**Known limitations:**

- Only programs that honour `HTTP_PROXY`/`HTTPS_PROXY`, or use ssh, get network. curl and git over HTTPS are verified; pip, npm, go, Node `fetch`, Claude Code and Codex are expected to work but not yet verified.
- Agents that need credentials work only if you mount them, which makes them readable inside.
- Toolchains, caches and everything outside the default folders are invisible until mounted.
- Devices must exist when masen starts; a device plugged in later, or one that reappears under another name (e.g. a board re-enumerating while being flashed), is not in the sandbox. Access still needs the host permissions or group (e.g. `dialout`); masen adds none. See [Devices](#devices).
- `git commit` needs an identity: mount `~/.gitconfig` `ro`, or pass `GIT_AUTHOR_*`/`GIT_COMMITTER_*` through `env`.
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
