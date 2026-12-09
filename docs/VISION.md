# Vision

## Problem
AI coding agents (Claude Code, Codex) and other untrusted programs run with the full rights of the user who starts them. They can read `~/.ssh`, other projects, shell history and every token in the environment, reach any host on the network, and use host services such as the SSH agent, D-Bus or the Docker socket. The agents' built-in sandboxes are part of the same software the user does not trust.

Running agents in containers helps, but typical setups still leave gaps:
- The network is open by default.
- Allowlists filter by IP address, so CDN-backed hosts break when their IPs change, and other hosts sharing an IP are reachable too.
- DNS queries are allowed, so data can leave through DNS tunnelling.
- Every project needs its own image build, with a lot of machinery to keep the image the same as the host.

Existing third-party sandboxes (e.g. Anthropic's sandbox-runtime, devsandbox, ai-jail) solve parts of this. None of them is a small, auditable tool that the user fully understands.

masen v1 addresses filesystem and network isolation. Keeping agent credentials out of the sandbox and logging what the agent does come later.

## Target users
Primarily the author: a Linux developer who does not trust AI coding agents or their implementations and wants to run them, and other programs, with access to one project folder, a few explicitly mounted paths and a short list of network hosts. Secondary use: sandboxing any other program the same way.

## Goals
- Run any program in a sandbox that sees only the current folder, read-only system folders and what the user explicitly mounts, and changes nothing outside the current folder unless the user mounts that path `rw`.
- Let the program reach the network only through a host-side proxy, and only allowlisted hosts.
- Keep the configuration on the host, outside the project and out of the sandbox's reach, and always show what it grants.
- Leave the choice of mounts to the user, make that responsibility unmistakable, and grow towards the author's daily tool for agent work.

## Non-goals
- No agent- or language-specific behaviour: no special handling for Claude Code or Codex at run time, and no detecting, installing or caching toolchains. The only agent-specific part is the text of the built-in starting profiles that `--edit` offers for a new profile (see *Editing profiles*); once saved, they are ordinary profiles. The user mounts what a program needs, credentials included, at their own risk.
- No automatic git identity.
- No resource limits (CPU, memory, disk, process count) in v1.
- Not a container runtime: no images, no registry, no orchestration.
- No macOS or Windows.
- No toolchain catalogs (the short list of built-in starting profiles is not one: it installs and detects nothing), cache volumes, tmux integration or git-repository-root requirement.
- No startup network self-check (`--check`); network isolation is verified by tests.
- Not built for a wide audience in v1; it is a personal tool first.

## Core capabilities
- **Run a sandboxed program:** `masen [OPTIONS...] <binary> [args...]`, interactive programs (agent TUIs) included; arguments after `<binary>` pass unchanged. masen forwards signals to the program and exits with its exit code; masen's own errors (bad profile, refused folder, sandbox setup) exit with 125, so they can be told apart from the program's exit codes. Works in any project folder, git repository or not. masen refuses to start in folders that are never a project: the home folder and every folder above it, `/`, `/usr`, `/etc`, `/proc`, `/dev`, `/sys`, `/run` and `/tmp` itself.
- **Default filesystem view:**
  - the current folder, read-write, changes persist (including `.git`);
  - `/usr`, `/etc` and the usual `/bin`, `/sbin`, `/lib`, `/lib64` links, read-only, with a short list of known sensitive `/etc` files (e.g. `/etc/environment`, `/etc/machine-id`) hidden; the full list is in `docs/ARCHITECTURE.md` and can grow;
  - a private `/tmp` and `/run`, a minimal `/dev`, the sandbox's own `/proc`;
  - a fresh, empty, in-memory home folder at the user's home path; nothing written there survives the run.
- **Mounts:** other paths are visible only when mounted, at the same absolute path, via `--mount PATH[:mode]` or the profile. Modes, from least to most access: `hide` (an empty file or folder replaces the real one), `ro` (the default), `overlay` (writable, but changes stay in memory and are discarded at exit) and `rw` (changes reach the host). A nested path's mode overrides its parent's, e.g. `.env:hide` or `secrets/:hide` inside the read-write current folder. Host sockets mount like any other path, but a mode does not limit what a socket allows: even `ro`, it grants whatever its service grants (the SSH agent signs, the Docker socket controls the host).
  - The default paths are the home folder, the current folder, `/usr`, `/etc`, `/bin`, `/sbin`, `/lib`, `/lib64`, `/lib32`, `/libx32` and the hidden `/etc` entries. An entry at a default path replaces the default, and the summary marks it as replaced: `$HOME: ro` shows the real home folder read-only instead of the empty one, `.: ro` or `.: overlay` keeps the agent from changing the current folder on the host, and an entry at a hidden `/etc` entry (e.g. `/etc/machine-id: ro`) un-hides it. The checks on the current folder stay as strict when its mode is replaced: a profile folder or a masen binary inside it is still refused, even with `.: ro` or `.: overlay`.
  - Entries at paths masen needs itself are refused: `/` itself, `/proc` and everything below it, `/dev`, `/tmp` and `/run` themselves, `/run/masen` and everything below it, and `/etc/ssh/ssh_config`. Paths below `/dev`, `/run` or `/tmp` stay allowed (e.g. `/dev/kvm`, an agent socket under `/run/user/`).
  - masen refuses a mount entry whose path, or a folder on the way to it, is a symlink inside the current folder or an `rw` mount, because the agent could have planted it to expose another host path on the next run. The error names the symlink and its target.
- **No host side effects:** masen never creates files or folders on the host, its own config included. A configured path that does not exist, nested ones included, is an error and masen does not start. The only exception is `--edit` (see *Editing profiles*): when the user saves a valid new profile, masen creates that file and any missing folders on the way to it.
- **No replaceable executables:** masen refuses to start when its own binary or the bubblewrap binary it runs (real location, symlinks followed) lies inside the current folder or an `rw` mount, because the agent could replace them and the next run would execute its code on the host.
- **Profiles on the host:** the configuration is a named profile, one file under `~/.config/masen/` written by the user. It holds mounts and modes, the network allowlist and environment variables to pass, and never holds secrets. An option (e.g. `--profile NAME`) selects a profile, which can be reused across projects; a missing named profile is an error. Without the option, masen uses the profile named by a hash of the current folder's absolute path, so the default is per project; if that profile does not exist, masen runs with the defaults (the current folder, no extra mounts, no network). Everything is configurable in the profile. The command line only selects the profile, opens it for editing (`--edit`), requests a dry run (`--dry-run`) and adds mounts for one run (`--mount PATH[:mode]`, repeatable); command-line mounts add to the profile's mounts and get the same checks, and the same path (after expanding `~` and relative paths) given both in the profile and on the command line is an error. The allowlist and environment variables are set only in the profile. Format, hash and option name are the architect's decision. Nothing of it is visible inside the sandbox unless the user mounts it; instead an environment variable (e.g. `MASEN=1`) tells programs they run in masen.
  - masen refuses a profile that is not a regular file, is a symlink, has more than one hardlink, is not owned by the user, or is writable by anyone but the user. A profile is expected to be mode 0644 (or stricter, such as 0600); masen refuses any profile that is group- or world-writable.
  - Every folder from `~/.config/masen/` up to the home folder must be owned by the user and not group- or world-writable (e.g. 0755 or 0700). Folders above the home folder are not checked.
  - masen refuses to start when the profile folder `~/.config/masen/` (whether it exists or not) overlaps the current folder or an `rw` mount (from the profile or `--mount`), in either direction: the profile folder lies inside the current folder or an `rw` mount, or the current folder or an `rw` mount is the profile folder or lies inside it (e.g. `~/.config/masen/foo.yaml: rw`).
  - A profile with an invalid or ambiguous entry is an error and masen does not start: unknown fields, two mount entries for the same path once `~` and relative paths are expanded (e.g. `~/x` and `/home/you/x`), or an `env` entry naming a variable masen sets itself (`HOME`, `MASEN`, the proxy variables). A variable named under `env` that is not set on the host is skipped and shown as unset in the summary.
  - Every refusal names the path and how to fix it (e.g. the `chmod` to run).
- **Editing profiles:** `masen --edit` opens the current folder's profile, and `masen --edit --profile NAME` opens a named profile, in the user's editor (`$VISUAL`, then `$EDITOR`, then `vi`), like `crontab -e`. No program runs.
  - `--edit` works in every folder, including those where a run is refused (e.g. the home folder). It takes only `--profile`; combined with `--mount`, `--dry-run` or a program it is a usage error.
  - Before the editor opens, the profile file and the folders up to the home folder get the same checks as for a run. If they fail, masen refuses with the same message naming the path and the fix, and the editor is not opened.
  - A profile that does not exist yet starts from the built-in starting profiles the user picks. When stdin and stderr are terminals, masen shows a menu on stderr with every built-in profile, none selected: the arrow keys move between rows, Space selects or unselects a row, Enter confirms, and Esc or Ctrl-C cancels. Enter with nothing selected starts from the empty template. Cancelling stops the edit (`<path> not changed`, exit 125) with nothing created. The choice comes before masen writes anything, and the terminal is restored on every exit. When stdin or stderr is not a terminal, masen shows no menu and starts from the empty template. An existing profile opens as it is, with no menu.
  - The empty template shows `mounts`, `allow` and `env` with an example each and the four modes, all commented out, so saving it unchanged grants nothing beyond the defaults.
  - The built-in starting profiles are `Claude` (Claude Code) and `Codex`: each holds the agent's program, its credentials file and the hosts it talks to, with the same content as its README example. Each is marked unverified in the menu and in the editor until the user has run it under masen.
  - Several selected profiles are merged into one text, once, before the editor opens: the mounts of all of them (a path with the same mode once), the union of `allow` and `env` in menu order without duplicates, and each profile's lines in their own commented block. The built-in profiles never give one path two different modes. Nothing is merged at run time: the saved file is an ordinary profile.
  - Every starting profile holds only `~` paths and no secrets, explains each line in a comment, and marks lines that depend on the installation (install paths, versions) with "adapt". Each profile, and every combination of them, passes the same checks as a saved profile, and masen's tests check that. A missing path still stops the run with an error naming it.
  - For the current folder's profile, the first line names the folder, because the file name is only a hash. Text from built-in profiles adds lines naming the profiles it came from, marking the unverified ones, and asking to adapt the lines marked "adapt".
  - On save, masen checks the edited text with the profile's own checks: format, unknown fields, modes, duplicate paths, allowlist entries and `env` names. If it is invalid, masen shows the error and offers to reopen the editor; the profile on the host changes only when the text is valid. Declining leaves the profile unchanged, and a missing profile stays missing.
  - Checks that depend on the current folder (missing mount paths, symlinks, overlaps, refused folders) do not block the save; they apply when the profile is used for a run.
  - Unchanged text from the empty template saves nothing ("no changes"). Unchanged text from built-in profiles makes masen ask `save it unchanged? [y/N]`: `y` saves it after the usual checks, anything else saves nothing and exits 0.
  - After a valid save masen prints a one-line confirmation naming the saved file (e.g. `saved /home/you/.config/masen/go.yaml`) and exits. It prints no summary and runs nothing; the next run shows the summary as usual.
  - masen creates a new profile only on a valid save, as mode 0600. Missing folders on the way (`~/.config/masen/`, and `~/.config/` if needed) are created as 0700. Quitting without saving leaves nothing on the host, and the permissions of existing files and folders are never changed.
  - Inside the sandbox, `--edit` cannot change the host's profiles: the profile folder is not there unless mounted, and then only `ro` or `overlay`.
- **Isolation:** an empty environment except a safe list (e.g. `TERM`, `LANG`, `PATH`, proxy variables) and variables the user names. No host sockets (SSH agent, gpg-agent, D-Bus, X11/Wayland, Docker/Podman) unless mounted. Own process and network namespaces, no DNS, protection against terminal input injection (`TIOCSTI`) and against leftover terminal input reaching the host shell after the run; the sandbox ends when masen exits.
- **Network through the proxy:**
  - An allowlist entry `host` permits plain `http://` to port 80 and tunnels to port 443; any other port, e.g. SSH to `github.com:22`, needs an explicit `host:port` entry.
  - Plain `http://` requests are forwarded only to the host the proxy checked, and always with that host as `Host`. A `Host` header the program sends is replaced, so a request can never address another site on the same IP address. HTTPS and SSH (e.g. git over SSH) go through pass-through tunnels, unchanged.
  - Matching is by host name: an IP-literal entry matches only that address, and an allowed name never grants access to other names on its IP addresses. The proxy refuses loopback, link-local (including cloud metadata `169.254.169.254`), private and other internal addresses, also when an allowed name resolves to one (DNS rebinding). A host-name entry never permits such an address, not even `localhost`; only an IP-literal entry for exactly that address does (e.g. `127.0.0.1:8080` or `[::1]:8080`).
  - SSH keys and `known_hosts` are mounted by the user if wanted.
- **Transparent output:**
  - Before every run masen prints: "DO NOT MOUNT SENSITIVE DATA YOU DON'T WANT TO SHARE WITH THE AGENT. DO NOT MOUNT FOLDERS WITH LINKS TO SENSITIVE DATA."
  - Every run also prints the full summary of what the sandbox can access: mounts with modes (`rw` and sockets highlighted), allowed hosts and tunnels, passed environment variables (secret-looking names such as `*TOKEN*`, `*SECRET*`, `*PASSWORD*`, `*KEY*` highlighted).
  - masen's messages go to stderr; stdout stays clean for the program. Messages are colored on a terminal and respect `NO_COLOR`. `--dry-run` shows what would run without running it.

## Threat model
**What masen v1 protects:** the host filesystem outside the current folder, system folders and mounts; host copies of `hide`, `ro` and `overlay` paths; the masen config, which lies outside the sandbox and cannot be changed from inside it; the masen and bubblewrap binaries used for the next run; host environment, sockets and services unless passed or mounted; internal network services (loopback, link-local, private addresses) unless allowed by an IP-literal entry for that address, also against DNS rebinding; egress to anything not allowlisted, including DNS tunnelling, and, at the proxy and for plain HTTP, other hosts sharing an allowed IP.

**What masen v1 does not protect:**
- **Anything the user mounts or passes.** masen does not refuse mounts for what they contain: mounting `$HOME` (`rw` is refused only because it contains the masen config), `~/.ssh`, an agent's credentials or a socket (the Docker socket amounts to full control of the host) exposes it.
- **Copies of hidden content:** `hide` hides the path only; copies elsewhere (git history, backups, editor swap files) stay readable.
- **Links:** a hardlink in the current folder or a mount exposes its target's content wherever it lives; a mounted path that is a symlink exposes its target (refused when the symlink lies inside the current folder or an `rw` mount); a symlink inside the sandbox reaches only what is mounted (otherwise it is broken); a symlink the agent creates in the current folder or an `rw` mount is followed by host tools after the run.
- **Anything in the current folder:** the agent can read, change or delete all of it. Commit or back up first.
- **Code in the current folder that later runs on the host:** git hooks (also in submodules), `.git/config` settings such as `core.hooksPath` or `core.fsmonitor`, `.envrc`, build files (`Makefile`, `package.json` scripts, ...), editor tasks and settings. Review the agent's changes (`git diff`, plus `.git/hooks/` and `.git/config`, which `git diff` does not show) before running anything in the project on the host.
- **Anything mounted `rw`,** including files that later run on the host.
- **The config, if the user mounts it:** mounting `~/.config/masen/` (or `~/.config`, or `$HOME`) `ro` or `overlay` makes the profiles readable inside the sandbox. Mounting it, or anything inside it, `rw` is refused, and so is running masen in it.
- **Terminal escape sequences:** the program's output reaches the host terminal unchanged. Depending on the terminal emulator, it can write to the clipboard (OSC 52), set the window title, show misleading hyperlinks (OSC 8), trigger notifications or exploit emulator bugs. Disable OSC 52 clipboard writes in the terminal if possible.
- **Data sent to allowlisted hosts:** an allowed host or tunnel can carry any data out.
- **NAT64 with a network-chosen prefix:** on networks whose NAT64 uses a prefix chosen by the operator, an allowed name can resolve to an address that the translator maps to an internal IPv4 address. masen recognises only the well-known prefix and refuses the local-use one. The name must still be allowlisted.
- **Domain fronting:** inside a tunnel to an allowed host, the agent can address another site served by the same CDN or front end; v1 does not see inside tunnels.
- **Bugs in masen's own proxy and relay:** they run on the host with the user's rights and read input from the sandbox.
- Readable files in `/etc` outside the hidden list.
- Kernel and bubblewrap vulnerabilities; bubblewrap is not a VM.

### Known limitations
- Only programs that honour `HTTP_PROXY`/`HTTPS_PROXY` (or use an SSH tunnel) get network.
- Agents that need credentials (Claude Code, Codex) work only if the user mounts them, which makes them readable inside.
- Toolchains, caches and anything outside the default folders are invisible until mounted.
- The home folder is fresh every run: sessions, history and settings written there are lost unless they live in an `rw` mount.
- `git commit` needs a user-provided identity, e.g. `~/.gitconfig` mounted `ro` or `GIT_AUTHOR_*`/`GIT_COMMITTER_*` passed through the config.
- Profiles are not shared or versioned with the project. Moving or renaming the project folder loses its default profile; named profiles keep working.
- The home folder and `overlay` mounts live in memory, so large writes there use RAM.
- masen does not run directly in the home folder; work in a project folder below it.
- masen cannot be run from inside the folder it sandboxes, including its own source checkout; install it elsewhere first.
- Hosts that resolve only through NSS modules (e.g. mDNS `.local`) must be allowlisted as IP addresses.
- Port 3128 on the sandbox's loopback is taken by masen's relay.

## Later versions
Not part of v1. Detailed reasoning is in `docs/IDEAS.md`.
- Credential injection by the proxy, with secrets stored on the host and bound to hosts.
- Claude Code support via a long-lived token swapped in by the proxy.
- `~/.claude` support using nested modes and `hide`.
- Codex support (feasibility unverified).
- More built-in starting profiles: Arduino, Android, SSH keys. Their facts are not gathered or verified. The Arduino IDE is a graphical program and needs a display socket; arduino-cli, Gradle and `adb` may not use the proxy variables (arduino-cli's own proxy setting, Gradle's JVM proxy settings, `adb`'s server on the host's loopback); serial and USB devices depend on the device question (see *Open questions*). An SSH keys profile would mount `~/.ssh/known_hosts` and one key `ro` and allow only `host:22` entries, never all of `~/.ssh` or `~/.ssh/config`; whether the summary highlights key files is open.
- Refusing to start when the project's `.git/config` holds a token.
- GitHub/git token injection.
- Exposing sandbox ports to the host.
- Traffic logging and TLS interception with a sandbox-only CA (v2).
- Warnings about links leading outside the mounted folders.
- `.git` protection: hooks and config read-only inside the sandbox.
- Filtering dangerous terminal escape sequences (e.g. OSC 52) from the program's output.

## Success criteria
Testing scopes are defined by the architect in `docs/ARCHITECTURE.md`.

## Constraints
- Linux only; requires unprivileged user namespaces. `overlay` needs bubblewrap 0.11.0 or newer (non-setuid) and Linux 5.11 or newer.
- Implemented in Go as a single binary that runs the sandbox, the proxy and everything it needs inside, with no dependency besides bubblewrap (no `socat`).
- Design and code small enough for one person to audit; fast startup.
- The user documentation must state the warning (see *Transparent output*) prominently.
- The user documentation (README) must have a *Usage* section that shows how to run a program under a profile, how to edit a profile with `masen --edit`, and real examples that run `claude` and `codex` under masen, including the mounts and allowlist each needs. The built-in `Claude` and `Codex` starting profiles have the same content as these examples.

## Decisions
- **Build instead of reusing sandbox-runtime, devsandbox or ai-jail:** the user does not trust third-party agent sandboxes and wants a small tool they understand.
- **No refused paths (reversed from IDEA.md):** IDEA.md asked masen to refuse mounting `$HOME`, `~/.ssh`, `~/.claude`, `~/.codex` and similar. What to mount is the user's responsibility, stated in the warning. Mounts are still never refused for what they contain. The exceptions are current folders that are never a project (the home folder and above, system folders, `/tmp` itself), which would be mounted `rw` without an explicit entry, and `rw` access to the masen config, which would let the agent rewrite its own sandbox.
- **Profile location checks:** symlinked profiles, profiles with more than one hardlink, and any overlap between the profile folder `~/.config/masen/` (existing or not) and the current folder or an `rw` mount are refused, in both directions (the profile folder inside them, or them at or inside the profile folder, e.g. `~/.config/masen/foo.yaml: rw`), so the agent can never write the config for its next run, including new profiles for other projects. `ro` and `overlay` mounts of the config stay allowed.
- **Profiles 0644 or stricter, folders checked up to the home folder:** anyone who can write the profile or a folder above it could swap the config. Group-writable counts as writable by others. On umask-002 systems this needs a one-time `chmod`. Folders above the home folder are not checked.
- **Refuse replaceable executables:** a masen or bubblewrap binary the agent can write would run the agent's code on the host on the next run, without any step by the user.
- **Overwrite `Host` instead of refusing a mismatch:** Go's proxy server takes the host from the request URL, so comparing the client's header is fragile. Always sending the checked host meets the actual goal, no other tenant on a shared IP, without depending on that comparison.
- **Ambiguous profiles are errors; unset variables are not:** duplicate mount paths and overrides of masen's own variables would make the result depend on hidden rules or bypass the proxy. An unset variable grants nothing, so it is only reported.
- **No output filtering in v1:** filtering terminal escape sequences means parsing the whole output stream, which breaks TUIs in subtle ways and adds code to audit. It is listed under *Later versions*; the threat model states the gap.
- **`--mount` on the command line alongside profiles:** one-off mounts without editing a profile. Only mounts get a command-line form; the allowlist and environment stay profile-only, so network and environment access is always written down. Command-line mounts get the same checks as profile mounts, and a path given in both places is an error instead of one silently overriding the other.
- **Entries at a default path replace it; masen's own paths are refused:** a mount at `$HOME` or `.` is a deliberate choice and is shown as replaced in the summary. `/`, `/proc`, `/dev`, `/tmp`, `/run`, `/run/masen` and `/etc/ssh/ssh_config` are refused because masen builds the sandbox on them. Refusing `/` also avoids exposing the whole host with one line. Un-hiding a hidden `/etc` entry works the same way, as an explicit entry shown in the summary. Replacing the current folder's mode with `ro` or `overlay` does not relax the checks on it; the user chose to keep them strict.
- **No symlinked mount paths inside writable mounts:** the agent can replace any path in the current folder or an `rw` mount with a symlink, and masen would mount the symlink's target on the next run with an unchanged-looking summary.
- **Exit code 125 for masen's own errors:** follows `env`, `docker` and `podman`, so callers can tell masen's errors from the program's.
- **Config on the host, outside the project (supersedes an in-repo `.masen`, first hidden, then read-only):** a config in the project, even mounted read-only, can be changed indirectly: the agent writes a blob, commit, stash or ref into the read-write `.git`, and host git (checkout, reset, stash pop, merge) later writes it into the working tree, so the next run uses the agent's config. Outside the project the sandbox cannot reach it. Costs: the config is no longer shared or versioned with the project. Gains: a cloned repository can no longer bring its own config, so no approval step is needed; masen uses the user's config as given and prints the summary on every run, with no first-run state.
- **Named profiles with a path-hash default, over one file per project keyed by its path:** a profile can be reused across projects and survives moving a folder when selected by name, while the hash default keeps the per-project behaviour without an option.
- **`--edit` opens the profile in the user's editor:** chosen over subcommands that change single entries (e.g. adding a mount or a host), so the file stays the one place the user reads and writes, with one set of checks. It is the only case where masen creates files on the host. The user asks for it explicitly, nothing is created unless the user saves a valid profile, and new files and folders are private (0600, 0700), so they pass masen's own checks without a `chmod`. A profile or folder that fails the checks is refused instead of repaired: someone else may have changed it, so the user should look at it before trusting it again. Kept simple: `vi` when no editor is set, `--edit` takes no other options, it works in every folder, so a named profile can be edited from anywhere, and a save prints only a one-line confirmation, not the summary (rejected: printing the summary after every save, like a dry run). A save is checked only for what the profile itself gets wrong, because a named profile is used in many folders and a mount that is missing in one of them is not an error in the file.
- **Usage examples for Claude Code and Codex in the README, not agent support:** the examples show how a user mounts and allows what these agents need, with the same options as any other program. masen still has no agent-specific behaviour (see *Non-goals*); the built-in starting profiles are text with the same content as the README examples.
- **Built-in starting profiles, chosen in a menu when `--edit` creates a profile (supersedes `--use PATH|URL` and a base layer):** the user wanted ready profiles for common agents. Rejected: `--use` with a path or URL, because a path the agent can write brings back the in-project config problem (see *Config on the host*), and a URL makes masen fetch from the network on the host and lets whoever controls the URL decide the sandbox's mounts and hosts. Rejected: a base profile applied under the user's profile at every run (`base:` or `--base`), because a masen update would change what is granted without any change in the user's file, and it needs merge rules and paths that exist on every machine. Chosen: texts built into the binary, merged when several are picked, and copied once into the editor, so nothing comes from the network, the file the user reads is exactly what is granted, the texts and their combinations are checked by masen's own tests, and upgrading masen never changes an existing profile. A checkbox menu (arrows, Space, Enter, Esc) was chosen over a numbered one-line prompt, with no fallback: without a terminal, the empty template is used. Version 1 ships `Claude` and `Codex`, both marked unverified until the user's manual run, so that choosing several has a use; Arduino, Android and SSH keys come later. Unchanged text from built-in profiles is saved only after an explicit `y`, so picking one and quitting creates nothing.
- **Internal addresses only through IP-literal entries:** an allowed host name never permits a loopback, link-local, private or other internal address, not even `localhost`; only an IP-literal entry for exactly that address does. A name that resolves to an internal address cannot be told apart from DNS rebinding, while an address written in the profile and shown in the summary is unambiguous. Cost: reaching a local service needs `127.0.0.1:8080`, not `localhost:8080`.
- **`/etc` read-only as a whole, minus a short hidden list:** chosen over a narrow subset, which could break ordinary commands in hard-to-predict ways.
- **Name `masen` (replaces the codename "bubbler"):** after Bill Masen in John Wyndham's *The Day of the Triffids*, who worked with triffids: useful, dangerous plants kept staked and docked. AI agents are the triffids, masen is the handler who puts them to work while keeping them contained, and Walter Lucknor, Masen's colleague who warned that the triffids were smarter than anyone thought, stands for today's scientists warning about AI. The user documentation should tell this story and open with Lucknor's words as its epigraph:

  > ‘Of the fact that they know what is the surest way to put a man out of action – in other words, they know what they’re doing. Look at it this way. Granted that they do have intelligence; then that would leave us with only one important superiority – sight. We can see, and they can’t. Take away our vision, and the superiority is gone. Worse than that – our position becomes inferior to theirs because they are adapted to a sightless existence, and we are not.’ – Walter Lucknor

  followed by: *masen keeps the triffids staked and your eyes open: every run shows exactly what the agent can reach.* Sight stands for the user's oversight, which is why the summary is printed on every run and the config stays out of the agent's reach.

  Chosen over glovebox, hotcell and safebox (taken by similar sandboxes), shoji, glassbox and franchise terms.
- **Proxy reached through a relay in masen itself:** chosen over pasta/slirp4netns with iptables, which brings back IP-based filtering, puts a real network stack in the sandbox and adds moving parts.

## Open questions
- **Clients and the proxy:** pip, npm, go, Node `fetch`, Claude Code and Codex are not yet verified through the proxy. The README examples for `claude` and `codex` depend on it. (architect)
- **Device nodes:** whether a mounted device such as `/dev/kvm`, a serial port (`/dev/ttyACM0`) or a USB device (`/dev/bus/usb/...`) can be opened inside the sandbox. masen binds paths without bubblewrap's `--dev-bind`, which may mount them `nodev` (unverified). A device must also exist when masen starts. (architect)
