# Architecture

## Overview
masen is one static Go binary that runs a program inside a bubblewrap (`bwrap`) sandbox. The binary has three roles:

1. **Host side** (`masen [--mount PATH[:mode]]... [--port ENTRY]... [--entrypoint NAME | <binary> [args...]]`): loads and checks the current folder's profile (or uses the defaults), chooses what to run (the given program, the named entrypoint, the only entrypoint, or the one picked in the menu), resolves mounts and ports, opens the host ports, prints the warning and summary to stderr, starts the proxy and the port forwarder in-process, relays the terminal through a pseudo-terminal, runs `bwrap`, forwards signals and exits with the program's exit code. `masen --inspect` does the same load, checks and mount resolution, then prints the summary, all entrypoint names and the planned ports. It shows no menu, opens no ports and starts nothing. The same role runs `--import` and `--edit`, which only edit profiles. `--import` copies the source text without expansion, makes `# masen profile for <folder>` its first line and opens the editor. Both save the text as it is, and if it fails the checks they print the first error and exit 125. Only text over 1 MiB is not saved; its private copy is kept.
2. **Sandbox init** (`/run/masen/masen __init`): the sandbox's first process. It takes the pseudo-terminal as controlling terminal, runs the relay on `127.0.0.1:3128` that hands every connection to the host proxy, and connects inbound port connections to the program's loopback port.
3. **SSH connect helper** (`/run/masen/masen __connect HOST PORT`): the `ProxyCommand` of the generated in-memory `/etc/ssh/ssh_config`; it opens a `CONNECT` tunnel through the relay.

The sandbox has its own user, PID, IPC, UTS, cgroup and network namespaces.
- **Network:** loopback only, no DNS. The only way out is a control socket passed in as a file descriptor (no file on the host). The host proxy allows only allowlisted names and ports and refuses internal addresses. The only way in is an exposed port.
- **Filesystem:** the current folder `rw`; `/usr`, `/etc` and the `/bin`, `/sbin`, `/lib*` links `ro` with a short list of sensitive `/etc` files hidden; private `/tmp`, `/run`, `/dev`, `/proc`; an empty in-memory home; plus the profile's and `--mount`'s entries.
- **Configuration:** at most one profile per folder, `~/.config/masen/project-<hash>.yaml` (SHA-256 of the physical path, truncated to 128 bits). Not visible inside unless mounted `ro` or `overlay`.
- **Variables:** a profile keeps its `${masen.*}` variables. Each load expands them again: a run, `--inspect` and the check after a save. masen expands only mount paths and entrypoint commands, after the YAML decode. It never expands host environment variables.

masen writes no state, cache, log or socket file on the host; only an `--import` save creates a file.

Every error masen reports, in any role, starts with a `masen:` line on stderr. masen's own failures exit 125; a program that cannot start exits 127 (not found) or 126; a proxy error after the run keeps the program's code. A program can also exit 125 itself, so scripts check for the `masen:` line as well as the code.

## Tech stack
| Area | Choice |
|---|---|
| Language | Go, `go 1.24.0` floor in `go.mod` (Debian 13's Go); CI builds with current stable Go; releases need Go 1.27.5 or newer (1.27.4 has standard-library vulnerabilities) |
| Build | `CGO_ENABLED=0`, `-trimpath`, static `linux/amd64` and `linux/arm64` |
| Sandbox | bubblewrap on `PATH`, non-setuid; 0.11.0+ and Linux 5.11+ for `overlay` |
| Profiles | YAML via `go.yaml.in/yaml/v3` with `KnownFields(true)` |
| CLI | standard `flag` with `ContinueOnError` |
| Terminal, syscalls | `golang.org/x/term`, `golang.org/x/sys/unix` |
| Proxy, downloads | standard `net/http`, `httputil.ReverseProxy`; pure-Go resolver on the host |
| CI | GitHub Actions, `.github/workflows/ci.yml`: `check` job (lint, govulncheck, unit, integration, race, cross-build) and `e2e` job |

Third-party modules are limited to `go.yaml.in/yaml/v3`, `golang.org/x/term` and `golang.org/x/sys`; adding one needs a decision here.

## Components
- `cmd/masen`: the only `main` package; dispatches to the three roles.
- `internal/hostrun`: host-side CLI: flags, refusals, choosing what to run, orchestration of a run and of `--inspect`, and the `--import`/`--edit` editing session.
- `internal/profile`: locates, checks (owner, mode, links, size), strictly decodes (YAML shape, order, duplicates, line numbers) and saves profiles. It expands the variables in the decoded values, so an error keeps its line number. Mounts decode directly into `spec.MountEntry`, the only mount type before resolution. Value rules come from `spec`.
- `internal/spec`: pure logic turning profile data, `--mount`, `--port` and the current folder into a checked sandbox spec; the only owner of mount, port, allow and env value rules. One preparation step checks the profile's values once and keeps the parsed result; save, run and `--inspect` use it. A run adds `--mount` and `--port` to the prepared values. Only checks that need the host's files (existence, symlinks, device types, writable sources, executables) wait for a run or `--inspect`.
- `internal/bwrap`: turns a spec into bubblewrap's arguments.
- `internal/summary`: the warning, the per-run summary and the refusals list after the run.
- `internal/control`: the channel between host and `__init`, with descriptor passing and a 256-connection cap.
- `internal/proxy`: host-side filtering HTTP/1.1 proxy (plain HTTP and `CONNECT`).
- `internal/forward`: opens exposed host ports and hands each connection into the sandbox.
- `internal/pipe`: joins two connections with half-close.
- `internal/term`: pseudo-terminal relay on the host side.
- `internal/menu`: the entrypoint menu: draws the rows on stderr, reads keys from stdin in raw mode (escape sequences decoded across reads), clears itself and returns the choice or a cancel. Signals are taken before raw mode; on a signal it clears, restores the terminal and leaves no reader on stdin.
- `internal/source`: reads an import source from a file or an `https://` URL. For a folder, `hostrun` reads that folder's profile through `profile`, with the same file checks as a run, and refuses a folder without a profile.
- `internal/sandboxinit`: the `__init` role.
- `internal/connect`: the `__connect` role.
- `templates/starter.yaml.tmpl`: the complete, advanced starter (Claude, VS Code, Git, GitHub CLI); tests load it with its variables expanded and check the result, not prose or comment order.
- `README.md`: a short quick start with one minimal, credential-free template. The user manual lives in `manual/`, one page per topic (usage, install, profiles, mounts, ports, network, entrypoints, import and edit, exit codes and errors, threat model, recipes), apart from the agent files in `docs/`; tests parse their examples.
- `Makefile`: `build` uses the static release flags; `test` runs unit tests without `-race`.

## Rules
- Profiles are per folder: `~/.config/masen/project-<hash>.yaml`. `masen --import <.yaml.tmpl path, https URL or folder with a masen profile>` creates them, and `masen --edit` changes them.
- No backward compatibility (no release yet): no code, message, test or README note exists only to say that something was removed.
- Never mount masen's own config folder `rw`.
- Error messages are quoted in the README or on their topic's `manual/` page, and tests check them. Change both together.
- Code, comments and tests never refer to `docs/VISION.md`, `docs/ARCHITECTURE.md`, `docs/IDEAS.md` or `docs/feature-*/`, and no test reads them. Comments state the rule themselves. Tests may read the README.

## Test commands
| Scope | Command |
|---|---|
| Lint | `test -z "$(gofmt -l .)" && go vet ./... && go vet -tags integration ./... && go vet -tags e2e ./...` |
| Vulnerabilities | `go run golang.org/x/vuln/cmd/govulncheck@latest ./...` (locally with `GOTOOLCHAIN=go1.27.5`) |
| Unit | `go test ./...` |
| Integration | `go test -tags integration ./...` |
| End-to-end (needs `bwrap`) | `go test -tags e2e -count=1 ./e2e/...` |
| Race (CI only) | `CGO_ENABLED=1 go test -race -tags integration ./...` |
| Cross-build | `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o /dev/null ./cmd/masen && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o /dev/null ./cmd/masen` |

`-race` runs only in CI, because ThreadSanitizer does not start on the arm64 development machine. `TestRefOwnership` skips without root; `overlay` tests skip on older bubblewrap. Tests use a temporary home and project and never bind a fixed host port. Asynchronous state is waited for, never sampled: wait for a condition with a deadline, read a copier's output only after it has finished, and check a negative only after a synchronisation point. Concurrent packages run their integration tests locally with `-count=20`.

## Decisions
- **Proxy reached by passing a `socketpair` descriptor, not a socket file or pasta:** no file is created on the host and no network stack enters the sandbox.
- **One binary, bind-mounted at `/run/masen/masen` with hidden `__init` and `__connect` roles:** no dependency besides bubblewrap, nothing written on the host.
- **Pseudo-terminal relay on top of `--new-session`:** `--new-session` alone breaks `/dev/tty`, password prompts and job control; the relay keeps `TIOCSTI` inside the sandbox.
- **Generated in-memory `ssh_config` with `ProxyCommand`, host `Include` lines dropped:** covers ssh, scp, rsync and git over SSH alike without touching host files.
- **Allowlist checked before any name resolution, exact names only:** unlisted names never reach DNS; wildcards would widen access silently.
- **`spec` is the shared core, everything else connects through `hostrun`:** `spec` imports no masen package; `profile`, `bwrap`, `summary`, `proxy` and `forward` may import it, `menu` only `summary` for escaping; so each is tested alone and every rule has one implementation.
- **Keep the `go 1.24.0` floor:** govulncheck fails only when masen calls a vulnerable symbol; then the module or Go is bumped, even past the floor. Module-only findings (e.g. GO-2026-5024 in x/sys v0.41.0) are accepted.
- **No messages during a run; refusals listed after it, escaped and capped at 100:** live output would garble agent TUIs.
- **The editor runs without a shell on a private 0600 copy:** the profile changes only on save, written by `rename` or `link`; a profile changed meanwhile is a conflict.
- **GUI programs through a mounted Wayland socket, with no code of their own:** the starter mounts `/run/user/${masen.UserID}/${masen.WaylandDisplay}` `ro`; `${masen.WaylandDisplay}` is never empty and never a path, so it can't widen the mount; X11, D-Bus and portals are not passed.
- **Hand-written entrypoint menu on `golang.org/x/term` raw mode, no TUI library:** one list and five keys don't justify another module.
- **Text that fails the checks is saved as it is; runs refuse it until `masen --edit` fixes it:** typed text is never lost, and `--edit` opens any profile that passes the file checks (owner, mode, links, size). Save and run report the first error with exit 125; host lookups wait for the run, so a profile can be written before its tools are installed.
- **One preparation step for save, run and `--inspect`:** the profile load (file checks, strict decode, variables) and the value checks of `spec` run once, in one order. So the three paths cannot disagree, and a new rule has one place.
- **Variables expanded in decoded values, not in the raw text:** an expanded value cannot change how YAML reads the file, so folder paths need no character rule and comments need none. Only mount paths and entrypoint commands hold paths, so only they are expanded. A profile copied to another folder keeps working. `allow`, `ports`, `env`, entrypoint names and descriptions stay as written.
