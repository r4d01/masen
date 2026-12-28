# Threat model and known limitations

masen runs a program in a [bubblewrap](https://github.com/containers/bubblewrap) sandbox. It is not a virtual machine. This page says what it protects and what it does not. The summary printed before every run shows what that run grants; read it each time.

## What masen protects

- The host filesystem outside the working directory, the system directories and your mounts.
- Host copies of `hide`, `ro` and `overlay` paths.
- The masen configuration, and the masen and bubblewrap binaries used for the next run.
- The host environment, sockets and services, unless you pass or mount them.
- Internal network services, unless you allow them, including against DNS rebinding.
- Egress to anything not on the allowlist, including DNS tunnelling. Plain HTTP also cannot reach another site on an allowed host's IP address (see below).

## Domain fronting and shared addresses

The proxy checks the destination of each request, not its content.

- **Plain HTTP.** The proxy forwards the request only to the checked host and sets that host as `Host`. Another site on the same IP address cannot be reached.
- **Tunnels (HTTPS, ssh).** The proxy checks the destination in the `CONNECT` request, which is the allowed `host:port`, and resolves that name itself. A request for a name that is not allowed is refused, even if the name points to the same address as an allowed one. After that the tunnel is opaque: masen copies bytes and does not look inside. Inside a tunnel to an allowed host, the program can ask for another site that the same front end serves (domain fronting). This is a limit of masen, not a setting.

**Risk:** an allowed host that sits behind a shared front end (a content network or a cloud load balancer) can lead to other sites of that front end. Allow only hosts you accept this for.

## What masen does not protect

- **Anything you mount or pass.** What to mount is your decision and your responsibility: masen does not refuse a mount because of its content. Mounting `$HOME`, `~/.ssh`, credentials, a socket or a device exposes it. A block device exposes the whole disk or partition. Even a `ro` socket still lets the program do what the socket allows: an SSH agent still signs, the Docker socket still controls the host.
- **Data sent to allowed hosts.** An allowed host or tunnel can carry any data out, including everything the program can read.
- **Anything in the working directory.** The program can read, change or delete it. Commit or back up first.
- **Code in the working directory that later runs on the host:** git hooks (also in submodules), `.git/config` settings such as `core.hooksPath` or `core.fsmonitor`, `.envrc`, build files (`Makefile`, `package.json` scripts), editor tasks. Review the changes (`git diff`, plus `.git/hooks/` and `.git/config`, which `git diff` does not show) before running anything of the working directory on the host. Also check `.git/commondir` and `.git/worktrees/*/commondir`: they can point git to a different configuration. The first file does not exist in a normal repository, and the others contain `../..`. The same goes for anything mounted `rw`.
- **Copies of hidden content.** `hide` hides the path only; copies elsewhere (git history, backups, editor swap files) stay readable.
- **Links.** A hardlink in the working directory or a mount exposes its target's content. A mounted symlink exposes its target. A symlink the program creates in the working directory or an `rw` mount is followed by host tools after the run.
- **Exposed ports.** Everyone who can reach the host address and port talks to the program. With an address that is not loopback, that is everyone on the network; on loopback it is every user and program on the host. A page served from the sandbox and opened in the host browser runs with the browser's network access, so open it in a separate browser profile.
- **The Wayland socket.** A program with the socket can open windows and read the clipboard while it has focus. On compositors that offer screen-capture or virtual-keyboard protocols to every app (wlroots-based ones such as sway), it can also see the screen and type into other windows.
- **The configuration, if you mount it.** Mounting `~/.config/masen/` (or `~/.config`, or `$HOME`) `ro` or `overlay` makes your project files readable inside. `rw` is refused. `masen --edit` inside the sandbox cannot change the host's project files. With `ro`, a program can also lock a project file and so block `masen --edit` on the host while it runs; with `overlay` it cannot.
- **Imported text.** Whoever controls a template decides what it grants. masen shows the text in the editor and does not judge it.
- **A moved directory.** Project files belong to a directory's path. After a move the new path has none, and the old file stays under its old name.
- **Terminal escape sequences.** The program's output reaches your terminal unchanged. Depending on the emulator it can write to the clipboard (OSC 52), set the window title, show misleading hyperlinks (OSC 8), trigger notifications or exploit emulator bugs. Disable OSC 52 clipboard writes in your terminal if you can. masen does not filter output.
- **A NAT64 prefix chosen by the network.** On a network whose NAT64 uses an operator-chosen prefix, an allowed name can resolve to an address that the translator maps to an internal IPv4 address. masen recognises only the well-known prefix and refuses the local-use one. The name must still be allowed.
- **Bugs in masen's proxy and relay,** which run on the host with your rights.
- **Readable files in `/etc`** outside the hidden list.
- **Kernel and bubblewrap vulnerabilities.**

## Known limitations

- Only programs that honour `HTTP_PROXY` and `HTTPS_PROXY`, or use ssh, get network. masen's tests cover curl and git over HTTP and HTTPS and ssh through the proxy. Other tools (pip, npm, go, Node `fetch`) are not tested; they should work if they honour the proxy variables.
- Agents that need credentials work only if you mount them, which makes them readable inside.
- Toolchains, caches and everything outside the default directories are invisible until mounted.
- Port 3128 cannot be exposed, and exposed ports are fixed at start.
- Devices must exist when masen starts.
- masen does not run directly in the home directory, or from inside the directory it sandboxes.
- There are no resource limits (CPU, memory, disk, processes).
- Linux only.

See [network](network.md) for how the allowlist and the proxy work.
