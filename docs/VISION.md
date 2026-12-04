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
- No agent- or language-specific support: no special handling for Claude Code or Codex, and no detecting, installing or caching toolchains. The user mounts what a program needs, credentials included, at their own risk.
- No automatic git identity.
- No resource limits (CPU, memory, disk, process count) in v1.
- Not a container runtime: no images, no registry, no orchestration.
- No macOS or Windows.
- No toolchain catalogs, cache volumes, tmux integration or git-repository-root requirement.
- No startup network self-check (`--check`); network isolation is verified by tests.
- Not built for a wide audience in v1; it is a personal tool first.

## Core capabilities
- **Run a sandboxed program:** `masen [OPTIONS...] <binary> [args...]`, interactive programs (agent TUIs) included; arguments after `<binary>` pass unchanged. masen forwards signals to the program and exits with its exit code. Works in any folder, git repository or not.
- **Default filesystem view:**
  - the current folder, read-write, changes persist (including `.git`);
  - `/usr`, `/etc` and the usual `/bin`, `/sbin`, `/lib`, `/lib64` links, read-only, with a short list of known sensitive `/etc` files (e.g. `/etc/environment`, `/etc/machine-id`) hidden;
  - a private `/tmp` and `/run`, a minimal `/dev`, the sandbox's own `/proc`;
  - a fresh, empty, in-memory home folder at the user's home path; nothing written there survives the run.
- **Mounts:** other paths are visible only when mounted, at the same absolute path, via `--mount PATH[:mode]` or the profile. Modes, from least to most access: `hide` (an empty file or folder replaces the real one), `ro` (the default), `overlay` (writable, but changes stay in memory and are discarded at exit) and `rw` (changes reach the host). A nested path's mode overrides its parent's, e.g. `.env:hide` or `secrets/:hide` inside the read-write current folder. Host sockets mount like any other path, but a mode does not limit what a socket allows: even `ro`, it grants whatever its service grants (the SSH agent signs, the Docker socket controls the host).
- **No host side effects:** masen never creates files or folders on the host, its own config included. A configured path that does not exist, nested ones included, is an error and masen does not start.
- **Profiles on the host:** the configuration is a named profile, one file under `~/.config/masen/` written by the user. It holds mounts and modes, the network allowlist and environment variables to pass, and never holds secrets. An option (e.g. `--profile NAME`) selects a profile, which can be reused across projects; a missing named profile is an error. Without the option, masen uses the profile named by a hash of the current folder's absolute path, so the default is per project; if that profile does not exist, masen runs with the defaults (the current folder, no extra mounts, no network). Apart from choosing the profile, everything is configurable in the profile; there are no other command-line-only options. Format, hash and option name are the architect's decision. masen refuses a profile that is not a regular file, is not owned by the user, or is writable by others. Nothing of it is visible inside the sandbox; instead an environment variable (e.g. `MASEN=1`) tells programs they run in masen.
- **Isolation:** an empty environment except a safe list (e.g. `TERM`, `LANG`, `PATH`, proxy variables) and variables the user names. No host sockets (SSH agent, gpg-agent, D-Bus, X11/Wayland, Docker/Podman) unless mounted. Own process and network namespaces, no DNS, protection against terminal input injection; the sandbox ends when masen exits.
- **Network through the proxy:**
  - An allowlist entry `host` permits plain `http://` to port 80 and tunnels to port 443; any other port, e.g. SSH to `github.com:22`, needs an explicit `host:port` entry.
  - Plain `http://` requests are forwarded, and refused when their `Host` header names a different host than the one the proxy checked and connects to. HTTPS and SSH (e.g. git over SSH) go through pass-through tunnels, unchanged.
  - Matching is by host name: an IP-literal entry matches only that address, and an allowed name never grants access to other names on its IP addresses. The proxy refuses loopback, link-local (including cloud metadata `169.254.169.254`) and private addresses unless an entry names that host or address, also when an allowed name resolves to one (DNS rebinding).
  - SSH keys and `known_hosts` are mounted by the user if wanted.
- **Transparent output:**
  - Before every run masen prints: "DO NOT MOUNT SENSITIVE DATA YOU DON'T WANT TO SHARE WITH THE AGENT. DO NOT MOUNT FOLDERS WITH LINKS TO SENSITIVE DATA."
  - Every run also prints the full summary of what the sandbox can access: mounts with modes (`rw` and sockets highlighted), allowed hosts and tunnels, passed environment variables (secret-looking names such as `*TOKEN*`, `*SECRET*`, `*PASSWORD*`, `*KEY*` highlighted).
  - masen's messages go to stderr; stdout stays clean for the program. Messages are colored on a terminal and respect `NO_COLOR`. `--dry-run` shows what would run without running it.

## Threat model
**What masen v1 protects:** the host filesystem outside the current folder, system folders and mounts; host copies of `hide`, `ro` and `overlay` paths; the masen config, which lies outside the sandbox; host environment, sockets and services unless passed or mounted; internal network services (loopback, link-local, private addresses) unless allowed, also against DNS rebinding; egress to anything not allowlisted, including DNS tunnelling, and, at the proxy and for plain HTTP, other hosts sharing an allowed IP.

**What masen v1 does not protect:**
- **Anything the user mounts or passes.** masen refuses nothing: mounting `$HOME`, `~/.ssh`, an agent's credentials or a socket (the Docker socket amounts to full control of the host) exposes it.
- **Copies of hidden content:** `hide` hides the path only; copies elsewhere (git history, backups, editor swap files) stay readable.
- **Links:** a hardlink in the current folder or a mount exposes its target's content wherever it lives; a mounted path that is a symlink exposes its target; a symlink inside the sandbox reaches only what is mounted (otherwise it is broken); a symlink the agent creates in the current folder or an `rw` mount is followed by host tools after the run.
- **Anything in the current folder:** the agent can read, change or delete all of it. Commit or back up first.
- **Code in the current folder that later runs on the host:** git hooks (also in submodules), `.git/config` settings such as `core.hooksPath` or `core.fsmonitor`, `.envrc`, build files (`Makefile`, `package.json` scripts, ...), editor tasks and settings. Review the agent's changes (`git diff`, plus `.git/hooks/` and `.git/config`, which `git diff` does not show) before running anything in the project on the host.
- **Anything mounted `rw`,** including files that later run on the host.
- **The config, if the user mounts it:** mounting `~/.config/masen/` (or `~/.config`, or `$HOME`) `rw` lets the agent change its own sandbox for the next run.
- **Data sent to allowlisted hosts:** an allowed host or tunnel can carry any data out.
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

## Later versions
Not part of v1. Detailed reasoning is in `docs/IDEAS.md`.
- Credential injection by the proxy, with secrets stored on the host and bound to hosts.
- Claude Code support via a long-lived token swapped in by the proxy.
- `~/.claude` support using nested modes and `hide`.
- Codex support (feasibility unverified).
- Agent templates written into a profile by `masen init`.
- Refusing to start when the project's `.git/config` holds a token.
- GitHub/git token injection.
- Exposing sandbox ports to the host.
- Traffic logging and TLS interception with a sandbox-only CA (v2).
- Warnings about links leading outside the mounted folders.
- `.git` protection: hooks and config read-only inside the sandbox.

## Success criteria
Testing scopes are defined by the architect in `docs/ARCHITECTURE.md`.

## Constraints
- Linux only; requires unprivileged user namespaces. `overlay` needs bubblewrap 0.11.0 or newer (non-setuid) and Linux 5.11 or newer.
- Implemented in Go as a single binary that runs the sandbox, the proxy and everything it needs inside, with no dependency besides bubblewrap (no `socat`).
- Design and code small enough for one person to audit; fast startup.
- The user documentation must state the warning (see *Transparent output*) prominently.

## Decisions
- **Build instead of reusing sandbox-runtime, devsandbox or ai-jail:** the user does not trust third-party agent sandboxes and wants a small tool they understand.
- **No refused paths (reversed from IDEA.md):** IDEA.md asked masen to refuse mounting `$HOME`, `~/.ssh`, `~/.claude`, `~/.codex` and similar. What to mount is the user's responsibility, stated in the warning.
- **Config on the host, outside the project (supersedes an in-repo `.masen`, first hidden, then read-only):** a config in the project, even mounted read-only, can be changed indirectly: the agent writes a blob, commit, stash or ref into the read-write `.git`, and host git (checkout, reset, stash pop, merge) later writes it into the working tree, so the next run uses the agent's config. Outside the project the sandbox cannot reach it. Costs: the config is no longer shared or versioned with the project. Gains: a cloned repository can no longer bring its own config, so no approval step is needed; masen uses the user's config as given and prints the summary on every run, with no first-run state.
- **Named profiles with a path-hash default, over one file per project keyed by its path:** a profile can be reused across projects and survives moving a folder when selected by name, while the hash default keeps the per-project behaviour without an option.
- **`/etc` read-only as a whole, minus a short hidden list:** chosen over a narrow subset, which could break ordinary commands in hard-to-predict ways.
- **Name `masen` (replaces the codename "bubbler"):** after Bill Masen in John Wyndham's *The Day of the Triffids*, who worked with triffids: useful, dangerous plants kept staked and docked. AI agents are the triffids, masen is the handler who puts them to work while keeping them contained, and Walter Lucknor, Masen's colleague who warned that the triffids were smarter than anyone thought, stands for today's scientists warning about AI. The user documentation should tell this story and open with Lucknor's words as its epigraph:

  > ‘Of the fact that they know what is the surest way to put a man out of action – in other words, they know what they’re doing. Look at it this way. Granted that they do have intelligence; then that would leave us with only one important superiority – sight. We can see, and they can’t. Take away our vision, and the superiority is gone. Worse than that – our position becomes inferior to theirs because they are adapted to a sightless existence, and we are not.’ – Walter Lucknor

  followed by: *masen keeps the triffids staked and your eyes open: every run shows exactly what the agent can reach.* Sight stands for the user's oversight, which is why the summary is printed on every run and the config stays out of the agent's reach.

  Chosen over glovebox, hotcell and safebox (taken by similar sandboxes), shoji, glassbox and franchise terms.
- **Proxy reached through a relay in masen itself:** chosen over pasta/slirp4netns with iptables, which brings back IP-based filtering, puts a real network stack in the sandbox and adds moving parts.

## Open questions
- **Clients and the proxy:** do common clients (curl, git over HTTPS, npm, pip, go) work through the proxy? (architect)
- **SSH route:** how tunnels are expressed, how ssh reaches the proxy, where `known_hosts` comes from. (architect)
- **Hidden `/etc` files:** the exact list. (architect)
- **Profile location checks:** should masen refuse a profile that is a symlink, or whose resolved location is inside the current folder or an `rw` mount? A symlink from `~/.config/masen/` into the project or an `rw` mount lets the agent edit the config directly. Undecided; the current check stays until then.
