# Vision

## Problem
AI coding agents (Claude Code, Codex) and other untrusted programs run with the full rights of the user who starts them: they can read `~/.ssh`, other source code and every token in the environment, reach any host, and use host services such as the SSH agent, D-Bus or the Docker socket. The agents' own sandboxes are part of the software the user does not trust.

Containers help but leave gaps: the network is open by default, allowlists filter by IP address (CDN-backed hosts break, other hosts on the same IP get through), DNS stays open for tunnelling, and each working directory needs its own image. Third-party sandboxes (sandbox-runtime, devsandbox, ai-jail) solve parts of this, but none is a small tool the user fully understands.

## Users
Primarily the author: a Linux developer who does not trust AI coding agents and wants to run them, and other programs, with access to one working directory, a few explicitly mounted paths and a short list of hosts. Secondary: sandboxing any other program the same way.

## Goals
- Run any program in a bubblewrap sandbox that sees only the working directory, read-only system directories and what the user mounts, and changes nothing outside the working directory unless a path is mounted `rw`.
- Let the program reach the network only through a host-side proxy, and only allowlisted hosts by name.
- Keep the configuration on the host, out of the sandbox's reach, and show what it grants before every run.
- Make the user's responsibility for mounts unmistakable, and grow into the author's daily tool for agent work.
- Stay small enough for one person to audit: one Go binary that needs only bubblewrap, with fast startup.

## Non-goals
- No agent- or language-specific behaviour at run time. Agent knowledge lives only in the starter template and one project file variable that expands to a path.
- No toolchain detection, installation, catalogs or cache volumes; no automatic git identity.
- No resource limits in v1.
- Not a container runtime: no images, registry or orchestration.
- Linux only (unprivileged user namespaces); no macOS or Windows.
- No startup network self-check; tests verify isolation.
- Not built for a wide audience in v1.

## Decisions
- **Own tool instead of sandbox-runtime, devsandbox or ai-jail:** the user does not trust third-party agent sandboxes and wants one they understand.
- **No paths refused for their content:** what to mount is the user's responsibility, stated in the warning. Only directories that are never a working directory, `rw` access to masen's config and masen's own sandbox paths are refused.
- **Project file on the host, outside the working directory:** a file in the working directory can be changed through `.git` and host git, so the agent could set up its next run. Cost: project files are not shared or versioned with the working directory.
- **The agent must never be able to set up the next run:** so masen refuses writable project files and binaries, and symlinked mount paths inside writable mounts.
- **One project file per working directory, created only by `--import` (a template, a URL or another directory's project file) and changed by `--edit`, never looked up in parent directories:** one way to find a project file, every project file seen in an editor before it is saved, and a run never creates files on the host.
- **Profiles in the project file, chosen by each entrypoint:** each program gets only the access it needs. A profile holds `mounts`, `env`, `allow` and `ports`, the same as the top level. An entrypoint adds the profiles in its `use` list to the top-level grants. A conflict is an error. The summary shows the result after the user chooses the entrypoint.
- **Project files keep `${masen.*}` variables, expanded on every load; never host environment variables:** project files and templates share one format and stay valid when a working directory moves or the session changes, while only the reviewed text decides what the sandbox reaches. Cost: the editor shows variables, not final paths, so the run summary and `--inspect` (which starts nothing and opens no ports) show them; expansion errors appear at run time.
- **Exit code 125 for masen's own errors:** the convention of `env`, `docker` and `podman`; a program can also exit 125, so it is a hint, not proof of the source.
- **Proxy reached through a relay in masen itself:** chosen over pasta or slirp4netns with iptables, which bring back IP filtering and a real network stack in the sandbox.
- **Internal addresses only through IP-literal entries:** a name resolving to one cannot be told apart from DNS rebinding.
- **No output filtering in v1:** parsing the output stream breaks TUIs and adds code to audit; the threat model states the gap.
