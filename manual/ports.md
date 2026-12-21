# Exposed ports

A program in the sandbox has only its own loopback, so a dev server it starts cannot be reached from the host. An exposed port is opened on the host by masen, and every connection to it is passed into the sandbox, to the program listening there. Set ports in the project file with `ports:` or for one run with `--port`; both can be used together.

If the server listens on port 3000 in the sandbox, add this entry to the project file. It opens host port 8080:

```yaml
ports:
  - "8080:3000"
```

To open host port 3000 as well for one run, use this command:

```sh
masen --port 3000 npm run dev
```

When both host ports are free, `http://localhost:8080` and `http://localhost:3000` reach the same server.

Risk: anything that can reach the host port can talk to the program in the sandbox. On the default address `127.0.0.1` that is every program of every user on your machine.

## The three forms

An entry is `PORT`, `HOSTPORT:PORT` or `ADDRESS:HOSTPORT:PORT` and nothing else, with no empty part. `PORT` is where the program listens in the sandbox, `HOSTPORT` is the port opened on the host (the same as `PORT` when left out), and `ADDRESS` is the host address (`127.0.0.1` when left out; write an IPv6 address in brackets).

| Entry | Host | Sandbox |
|---|---|---|
| `3000` | `127.0.0.1:3000` | 3000 |
| `8080:3000` | `127.0.0.1:8080` | 3000 |
| `0.0.0.0:8080:3000` | all host addresses, port 8080 | 3000 |
| `[::1]:8080:3000` | `[::1]:8080` | 3000 |

Risk: an address that is not loopback, such as `0.0.0.0`, opens the program to everyone who can reach the host. The summary marks it `open to the network`.

## Rules

- Only TCP is exposed.
- Quote every entry in YAML. An unquoted `[::1]:8080:3000` starts a YAML list, and an unquoted `8080:3000` can be read as a number in some YAML versions.
- The program must listen on the sandbox's `127.0.0.1`, `::1` or all addresses, on a port from 1024 up. masen tries `127.0.0.1` first, then `::1`. Ports below 1024 and port 3128 (masen's own relay) cannot be exposed.
- Two entries with the same host port merge when their address and sandbox port are the same. Otherwise masen refuses them, also when only the addresses are different. This applies to the project file and `--port` together.
- The ports are opened before the summary and closed when masen exits. They are fixed at start: a port the program opens later is not exposed.
- At most 256 connections are open at once, over all ports. A connection over the cap is closed at once and counted; after the run it is listed as `- exposed ports  inbound connection dropped (over 256 open at once)`, with the count.
- A connection to a port where the program does not listen is closed at once.

The summary lists them under `Ports:`, as `127.0.0.1:3000 -> sandbox 3000  command line` (or `top level`, or `profile NAME`), and `none` when there are none.

`masen --inspect` shows the planned ports and does not open them. See [usage.md](usage.md).

## Errors

All exit 125, before anything starts, each with its fix:

```
masen: port "x": "x" is not a port number; write PORT, HOSTPORT:PORT or ADDRESS:HOSTPORT:PORT, for example 3000, 8080:3000, 127.0.0.1:8080:3000 or [::1]:8080:3000
masen: port "::3000": not a port entry; write PORT, HOSTPORT:PORT or ADDRESS:HOSTPORT:PORT, for example 3000, 8080:3000, 127.0.0.1:8080:3000 or [::1]:8080:3000
masen: port "127.0.0.1:3000": "127.0.0.1" is not a port number; write PORT, HOSTPORT:PORT or ADDRESS:HOSTPORT:PORT, for example 3000, 8080:3000, 127.0.0.1:8080:3000 or [::1]:8080:3000
masen: port "localhost:8080:3000": "localhost" is not an IP address (write IPv6 in brackets); write PORT, HOSTPORT:PORT or ADDRESS:HOSTPORT:PORT, for example 3000, 8080:3000, 127.0.0.1:8080:3000 or [::1]:8080:3000
masen: port "70000": 70000 is not a port number from 1 to 65535
masen: port "80": programs in the sandbox cannot listen below 1024; let the program listen on 1024 or above and write HOSTPORT:PORT, for example 80:8080
masen: port "3128": sandbox port 3128 is taken by masen's relay; let the program listen on another port
masen: port "3000" (top level) and "0.0.0.0:3000:3000" (command line) both use host port 3000 with different values; remove one or choose another host port
masen: port "3000": cannot open 127.0.0.1:3000 on the host: address already in use; stop the program using it or choose another host port with HOSTPORT:3000
masen: port "192.0.2.1:3000:3000": cannot open 192.0.2.1:3000 on the host: cannot assign requested address; use an address this host has, or 0.0.0.0
masen: port "80:8080": cannot open 127.0.0.1:80 on the host: permission denied; choose a host port from 1024 up, for example 8080:8080
```

The message names the two entries as written, with the source of each: `top level`, `profile NAME` or `command line`.
