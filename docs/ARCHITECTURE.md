# Architecture

## Overview
masen is one static Go binary that runs a program inside a bubblewrap (`bwrap`) sandbox. The binary has three roles:

1. **Host side** (`masen [--mount PATH[:mode]]... [--port ENTRY]... [--entrypoint NAME | <binary> [args...]]`): loads and checks the project file (or uses the defaults), chooses what to run, builds the spec from the merged grants of that choice, and prints the warning and summary to stderr. Then it opens the host ports and starts the proxy and the port forwarder in-process. It relays each host terminal through its own pseudo-terminal, runs `bwrap` and forwards signals. If the sandbox init reports a stop of the program, masen restores the terminal and stops too. If stdin is not the controlling terminal of masen, masen resumes the program at once. It exits with the program's exit code. `--inspect` stops after the summary of the top level and lists each entrypoint with its `use` list; `--inspect --entrypoint NAME` prints exactly the summary that a run of NAME prints. `--import` copies a source text without expansion, makes `# masen project file for <directory>` its first line and opens the editor. `--edit` opens the project file. Both save the text as it is; if it fails the checks, they print the first error and exit 125.
2. **Sandbox init** (`/run/masen/masen __init`): the sandbox's first process. If stdin is a terminal, it takes the pseudo-terminal of stdin as controlling terminal. It then also reports each stop of the program on the control channel. It runs the relay on `127.0.0.1:3128` that hands every connection to the host proxy, and it connects inbound port connections to the program's loopback port.
3. **SSH connect helper** (`/run/masen/masen __connect HOST PORT`): the `ProxyCommand` of the generated in-memory `/etc/ssh/ssh_config`; it opens a `CONNECT` tunnel through the relay.

The sandbox has its own user, PID, IPC, UTS, cgroup and network namespaces.
- **Network:** loopback only, no DNS. The only way out is a control socket passed in as a file descriptor (no file on the host). The host proxy allows only allowlisted names and ports and refuses internal addresses. The only way in is an exposed port.
- **Filesystem:** the working directory `rw`; `/usr`, `/etc` and the `/bin`, `/sbin`, `/lib*` links `ro` with a short list of sensitive `/etc` files hidden; private `/tmp`, `/run`, `/dev`, `/proc`; an empty in-memory home; plus the merged grants' and `--mount`'s entries.
- **Configuration:** at most one project file per working directory, `~/.config/masen/project-<hash>.yaml` (SHA-256 of the physical path, truncated to 128 bits). Not visible inside unless mounted `ro` or `overlay`; masen refuses `rw`. masen writes no state, cache, log or socket file on the host. Only `--import` and `--edit` write files: the project file and a temporary editing copy.
- **Grants:** the top-level `mounts`, `env`, `allow` and `ports` always apply. An entrypoint adds the profiles in its `use` list, in that order; `masen PROGRAM` gets only the top level. Identical entries from two sources merge. The same mount destination with a different mode, or the same host port with a different value, is an error that names both sources (`top level`, `profile NAME`, `command line`).

Every error masen reports, in any role, starts with a `masen:` line on stderr. masen's own failures exit 125; a program that cannot start exits 127 (not found) or 126; a proxy error after the run keeps the program's code. A program can also exit 125 and print a line that starts with `masen:`. So the code and the prefix are hints for a person, and a script cannot use them as proof of the source.

## Tech stack
| Area | Choice |
|---|---|
| Language | Go, `go 1.24.0` floor in `go.mod` (Debian 13's Go); CI builds with current stable Go; releases need Go 1.27.5 or newer (1.27.4 has standard-library vulnerabilities) |
| Build | `CGO_ENABLED=0`, `-trimpath`, static `linux/amd64` and `linux/arm64` |
| Sandbox | bubblewrap on `PATH`, non-setuid; 0.11.0+ and Linux 5.11+ for an `overlay` directory |
| Project files | YAML via `go.yaml.in/yaml/v3` with `KnownFields(true)` |
| CLI | standard `flag` with `ContinueOnError` |
| Terminal, syscalls | `golang.org/x/term`, `golang.org/x/sys/unix` |
| Proxy, downloads | standard `net/http`, `httputil.ReverseProxy`; pure-Go resolver on the host |
| CI | GitHub Actions, `.github/workflows/ci.yml`: `check` job (lint, govulncheck, unit, integration, race, cross-build) and `e2e` job |

Third-party modules are limited to `go.yaml.in/yaml/v3`, `golang.org/x/term` and `golang.org/x/sys`; adding one needs a decision here.

## Components
- `cmd/masen`: the only `main` package; dispatches to `internal/hostrun`, `internal/sandboxinit` (`__init`) and `internal/connect` (`__connect`).
- `internal/hostrun`: host-side CLI: flags, refusals, choosing what to run, orchestration of a run and of `--inspect`, and the `--import`/`--edit` editing session.
- `internal/project`: locates, checks (owner, mode, links, size), strictly decodes (YAML shape, order, duplicates, line numbers) and saves project files. Only `openChecked` opens a project file, so every command uses the same file checks. `LockForEdit` also locks the file and keeps it open until `Unlock`. `File` is the whole file and `Profile` one item of `profiles`; both embed `Grants`. The decode refuses a duplicate profile name and a `use` name without a profile. It expands the variables in the decoded values, so an error keeps its line number. Mounts decode directly into `spec.MountEntry`, the only mount type before resolution. Value rules come from `spec`.
- `internal/spec`: pure logic turning grant sources, `--mount`, `--port` and the working directory into a checked sandbox spec; the only owner of mount, port, allow and env value rules and of the merge. `PrepareSources` takes labelled sources in order, merges them, refuses conflicts and keeps the parsed result. `hostrun` makes the sources and prepares the top level, each profile alone and each entrypoint; save, run and `--inspect` use this step. A run adds `--mount` and `--port` to the prepared values. Only checks that need the host's files (existence, symlinks, device types, writable sources, executables) wait for a run or `--inspect`.
- `internal/bwrap`: turns a spec into bubblewrap's arguments.
- `internal/summary`: the warning, the summary of one run (each grant with its source) and the refusals list after the run.
- `internal/escape`: the only function that makes text safe to print on a terminal; the result has no line break.
- `internal/control`: the channel between host and `__init`, with descriptor passing and a 256-connection cap.
- `internal/proxy`: host-side filtering HTTP/1.1 proxy (plain HTTP and `CONNECT`).
- `internal/forward`: opens exposed host ports and hands each connection into the sandbox. `internal/pipe` joins two connections with half-close, also for `sandboxinit`.
- `internal/term`: pseudo-terminal relay on the host side. It opens one pseudo-terminal for each different host terminal. It compares terminals by device number, because two paths can be the same terminal. If a host terminal closes, it closes the master of the related pseudo-terminal, so the program loses its terminal as without masen. The signs are a hangup or the end of input on stdin, or the error `EIO`. Other write errors do not count, because stdin can be a read-only terminal.
- `internal/menu`: the entrypoint menu: draws the rows on stderr, reads keys from stdin in raw mode (escape sequences decoded across reads), clears itself and returns the choice or a cancel. Signals are taken before raw mode; on a signal it clears, restores the terminal and leaves no reader on stdin.
- `internal/source`: reads an import source from a file or an `https://` URL. For a directory, `hostrun` reads that directory's project file through `project`, with the same file checks as a run, and refuses a directory without a project file.
- `templates/starter.yaml.tmpl`: the complete, advanced starter (Claude, VS Code, Git); tests load it with its variables expanded and check the result, not prose or comment order.
- `README.md`: a short quick start with one minimal, credential-free template. The user manual lives in `manual/`, one page per topic (usage, install, project files and profiles, mounts, ports, network, entrypoints, import and edit, exit codes and errors, threat model, recipes), apart from the agent files in `docs/`; tests parse their examples.

## Rules
- No backward compatibility (no release yet): no code, message, test or README note exists only to say that something was removed.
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

`-race` runs only in CI, because ThreadSanitizer does not start on the arm64 development machine. `TestRefOwnership` skips without root; `overlay` tests skip on older bubblewrap. Tests use a temporary home and working directory and never bind a fixed host port. Asynchronous state is waited for, never sampled: wait for a condition with a deadline, read a copier's output only after it has finished, and check a negative only after a synchronisation point. Concurrent packages run their integration tests locally with `-count=20`.

## Decisions
- **One binary, bind-mounted at `/run/masen/masen` with hidden `__init` and `__connect` roles, reaching the proxy through a `socketpair` descriptor (not a socket file or pasta):** no dependency besides bubblewrap, no file written on the host, and no network stack in the sandbox.
- **Pseudo-terminal relay on top of `--new-session`, one pseudo-terminal for each host terminal:** `--new-session` alone breaks `/dev/tty`, password prompts and job control; the relay keeps `TIOCSTI` inside the sandbox. Streams on one terminal share a pseudo-terminal, so their output keeps its order. Only the terminal on stdin gets raw mode and sends input, and only its pseudo-terminal becomes a controlling terminal. If stdin is a pipe, a file or `/dev/null`, `/dev/tty` fails immediately with `ENXIO`, and the host terminal stays in its normal mode. Raw mode with piped stdin breaks pipelines: Ctrl-C does not stop the producer, and the terminal can stay in raw mode.
- **After a stop of the program, masen stops its own process group with `SIGTSTP`, not `SIGSTOP`:** the kernel ignores `SIGTSTP` if no shell can resume masen, so masen can resume the program. After `SIGSTOP`, masen would stay stopped. After `fg`, masen sets raw mode and resumes the full process group of the program. After `bg`, masen stops again, because it needs the terminal. If stdin is not the controlling terminal of masen, no shell can give the terminal back, so masen does not stop. For the same reason, masen does not wait for the foreground of a closed terminal.
- **Generated in-memory `ssh_config` with `ProxyCommand`, host `Include` lines dropped:** covers ssh, scp, rsync and git over SSH alike without touching host files.
- **Allowlist checked before any name resolution, exact names only:** unlisted names never reach DNS; wildcards would widen access silently.
- **`spec` is the shared core, everything else connects through `hostrun`:** `spec` imports no masen package; `project`, `bwrap`, `summary`, `proxy` and `forward` may import it; so each is tested alone and every rule has one implementation. `escape` also imports no masen package; `hostrun`, `summary`, `menu`, `connect` and `sandboxinit` may import it.
- **Keep the `go 1.24.0` floor:** govulncheck fails only when masen calls a vulnerable symbol; then the module or Go is bumped, even past the floor. Module-only findings (e.g. GO-2026-5024 in x/sys v0.41.0) are accepted.
- **No messages during a run, and a time limit for terminal output after it:** live output would garble agent TUIs, so masen lists the refusals after the run, escaped and capped at 100. A paused terminal must not hold masen back. So each wait for terminal output after the run has a limit; masen then drops the rest and keeps the exit code. If stderr is a pipe or a file, masen waits for its reader without a limit. masen never sets `O_NONBLOCK` on a host terminal, because other programs share this flag; a blocked write ends with the process.
- **The editor runs without a shell on a private 0600 copy:** the project file changes only on save, written by `rename` or `link`. Before the write, masen compares the project file with the original and refuses a changed one. With `rename`, a change after this comparison is lost if the other program does not take the lock. A refused save, an oversized text, an unreadable copy or a failed write keeps the copy and prints its path.
- **`--edit` holds an exclusive, non-blocking `flock` on the project file itself, without a lock file:** a second `--edit` stops before its editor starts, and the kernel releases the lock when masen ends. A save replaces the file, so masen checks after the lock that the path still names the locked file. The editor does not get the descriptor, because an editor that outlives masen would keep the lock. If the file system cannot lock the file, `--edit` refuses. A run, `--inspect` and `--import` take no lock, because they never replace an existing project file.
- **Text that fails the checks is saved as it is; runs refuse it until `masen --edit` fixes it:** typed text is never lost, and `--edit` opens any project file that passes the file checks (owner, mode, links, size) and that it can lock. Save and run report the first error with exit 125; host lookups wait for the run, so a project file can be written before its tools are installed.
- **One preparation step for save, run and `--inspect`:** the project file load (file checks, strict decode, variables) runs first. Then the value checks and the merge of `spec` run for the top level, each profile alone and each entrypoint, in this order. So the three paths cannot disagree, a conflict shows on save and not at run time, and a new rule has one place. An invalid value in a profile stops every run, also if no entrypoint uses the profile. A conflict between sources in the project file is an error only of the entrypoint that combines them.
- **Variables expanded in decoded values, not in the raw text:** masen expands variables after it decodes YAML. Thus an expanded value cannot change how YAML reads the file, and the expansion needs no character rule for the working directory or for comments. During import, masen also writes the working directory into the first comment. This path must be UTF-8 and cannot contain control characters, U+2028 or U+2029. Only mount paths and entrypoint commands hold paths, so only they are expanded. A project file copied to another directory keeps working. `allow`, `ports`, `env`, entrypoint names and descriptions stay as written.
