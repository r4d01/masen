# Network

The sandbox has only loopback and no DNS. The one way out is masen's proxy, which runs on the host and which the sandbox reaches through an inherited file descriptor (no file or socket is created). masen sets `HTTP_PROXY` and `HTTPS_PROXY` (and the lowercase forms) to `http://127.0.0.1:3128`, so a program gets network only if it honours these variables or uses ssh. Any other client has no route out. Port 3128 on the sandbox's loopback belongs to masen's relay.

The proxy lets a request through only if its destination is in the `allow` list of the directory's project file. The allowlist is written in the project file only; there is no command-line form, so network access is always written down.

## The allowlist

```yaml
allow:
  - proxy.golang.org
  - github.com:22
  - "[::1]:8080"
```

**Risk:** every host you list can receive any data the program can read, including files you mounted and variables you passed. masen does not look at what is sent. Allow only hosts the program needs.

How entries match:

- `host` permits plain `http://` to port 80 and tunnels (`CONNECT`) to port 443.
- `host:port` permits tunnels and plain HTTP to that port. Any other port needs its own entry; ssh to `github.com:22` needs `github.com:22`.
- Names match exactly and case-insensitively. There are no wildcards: `example.com` does not allow `www.example.com`.
- An IP-literal entry matches only that address. Write IPv6 literals in brackets, with or without a port: `[::1]` or `[::1]:8080`. A bare `::1` is refused.
- Hosts that resolve only through NSS modules (for example mDNS `.local` names) must be allowlisted as IP addresses.

## What the proxy checks

1. **The destination is checked first, and nothing is resolved before it passes.** For a tunnel, the destination is the `host:port` in the `CONNECT` request. For plain HTTP, it is the host and port of the absolute `http://` URL. A name that is not on the list is never looked up, so the proxy cannot carry DNS tunnelling.
2. **Plain HTTP goes only to the checked host.** masen sends the request to the checked host and always sets that host as `Host`, whatever the program sent. Other sites on the same IP address cannot be addressed this way.
3. **HTTPS and ssh go through unchanged tunnels.** masen connects to the checked destination and then copies bytes both ways. It does not read them. What is said inside the tunnel, such as the TLS server name or an HTTP `Host` header, is not checked. See [domain fronting](threat-model.md#domain-fronting-and-shared-addresses).
4. **Internal addresses are refused.** Loopback, link-local (including the cloud metadata address `169.254.169.254`), private, carrier-grade NAT, multicast, documentation and similar ranges are refused. This also applies when an allowed name resolves to one (DNS rebinding). Only an IP-literal entry equal to that address lifts the refusal. A host-name entry never does, `localhost` included. To reach a service on the host's loopback, allow its address, for example `127.0.0.1:8080`, not `localhost:8080`.

   **Risk:** `127.0.0.1:8080` gives the program the service on the host's port 8080, with whatever that service can do. Allow it only if you trust the program with that service.
5. **Local-use NAT64 is refused for host names.** An address in `64:ff9b:1::/48` is refused when a host-name entry resolves to it, because the local network chooses how an IPv4 address is encoded there, so masen cannot tell which one it holds. An equal IP-literal entry still allows it. The well-known prefix `64:ff9b::/96` is allowed only when the IPv4 address inside it is allowed. A NAT64 prefix your network chose itself cannot be recognised (see the [threat model](threat-model.md)).

## Refused requests

Nothing is printed during the run, so a terminal UI is not garbled. After the run, masen lists the requests the proxy refused: method, host and port, the reason, and `(xN)` for repeats. The list shows at most 100 entries, then `and N more`. The program itself gets a `403` with the reason. If stderr is a terminal that does not accept output, masen waits a maximum of 0.5 seconds for the list and then drops it. If stderr is a pipe or a file, masen waits for the reader. See [exit codes and errors](exit-codes.md).

Two more entries can appear:

- `- control channel`, with a count, when the channel between the sandbox and masen refused connections from the sandbox (a descriptor that failed validation, or more than 256 open connections).
- `- exposed ports`, with a count, when inbound connections to [exposed ports](ports.md) were dropped over the cap of 256.

A request that was allowed but failed upstream (the name did not resolve, the connection failed) gets `502` and is **not** listed, because it was not refused.

To allow a refused request, add its host (and port) to `allow` with `masen --edit`, after asking whether the program should reach it at all.

## ssh and `known_hosts`

When the host has `/etc/ssh/ssh_config`, masen provides an in-memory copy of it with a `ProxyCommand` block on top and its `Include` lines dropped (each becomes a `# masen: dropped:` comment). ssh, scp, rsync and git over SSH then go through the proxy. The allowlist still needs a `host:22` entry. A `ProxyCommand` or `ProxyJump` in a `~/.ssh/config` you mount takes precedence, because ssh reads the user's file before the system one. Without `/etc/ssh/ssh_config` on the host, ssh has no route out.

Settings from the host's drop-in files (`/etc/ssh/ssh_config.d/`) are not used in the sandbox. If you need one, put it in a `~/.ssh/config` that you mount. An `Include` of a root-owned file in a mounted `~/.ssh/config` makes ssh fail with "Bad owner or permissions", because root-owned files appear as owned by `nobody` in the sandbox.

masen provides no host keys and does not change ssh's host-key settings, so this is ssh's own behaviour (masen's tests do not cover it). ssh reads `/etc/ssh/ssh_known_hosts` (part of the read-only `/etc`, if the host has it) and `~/.ssh/known_hosts`. The latter exists only if you mount it or `~/.ssh`.

- Mounted `ro`, ssh verifies known hosts and only warns that it cannot add new ones.
- With neither file, ssh asks for confirmation on the terminal. The answer is kept in the in-memory home and lost after the run. Without a terminal, the connection fails, which is safe.

**Risk:** mounting `~/.ssh` also exposes your private keys to the program, and the program can send them to every allowed host. Mount only the files ssh needs (`~/.ssh/known_hosts` `ro`, and a key only if the program must use it).
