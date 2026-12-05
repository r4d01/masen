# Plan

## Open features

### P2

#### 002-spec
- **Status:** to do
- **Depends on:** 001-project-skeleton
- **Touches:** internal/spec/
- **Goal:** The pure-logic `spec` package: turns profile data, `--mount` entries, the current folder and the host environment into an ordered, checked `Spec` (mounts, environment, allowlist).
- **Acceptance criteria:**
  - `Build` behaves as `docs/ARCHITECTURE.md` describes for `internal/spec`. It covers:
    - path resolution (`~`, relative paths, cleaning), existence checks and `EvalSymlinks` sources
    - the symlink-in-writable-places check
    - duplicate destinations
    - socket detection
    - the default mounts, including the built-in hidden `/etc` list and the generated `ssh_config` entry
    - entries at default paths, marked as replaced
    - refused mount paths
    - ordering, and rename-protection self-binds
  - Each mount records its mode, its origin (default, profile, command line) and whether it replaces a default.
  - Environment assembly: the safe list, the variables masen sets, profile `env` names (unset names reported as unset), and an error for names masen sets itself.
  - Allowlist parsing (`host`, `host:port`, IP literals including `[::1]:8080`) and matching (exact, case-insensitive, trailing dot removed, default ports 80/443), exported for `proxy`.
  - `spec` imports only the standard library. It declares its own input types (profile mounts, allow and env entries as plain values), so it doesn't import `internal/profile`. `hostrun` maps one to the other.
  - Unit tests cover every `spec`-related item in the Unit scope: path and mode resolution, ordering, duplicates (within the profile and against `--mount`), rename protection, environment, allowlist, default-path replacement, the symlink check, and refused mount paths including spellings that clean to them.
- **Tests:** Lint, Unit.
- **Plan:**
  1. Declare the types in `internal/spec/types.go`: `Mode` (`hide`, `ro`, `overlay`, `rw`, with a `ParseMode`), `Origin` (default, profile, command line), `MountEntry` (raw path, mode, origin) as input, and the output `Spec` with `Mounts []Mount`, `Env`, `Unset []string` and `Allow []AllowEntry`. A `Mount` records at least: destination, resolved source, mode, origin, whether it is a folder, a symlink to recreate (for `/bin` and similar), a socket, a replaced default, or a rename-protection self-bind, and whether it comes from the built-in hidden list. Write the input as one struct (`Input`) holding the profile entries, the command-line entries, `Cwd`, `Env []string` (or a map), the masen executable path and the `env` names. `Build(Input) (Spec, error)` is the architecture's `Build(profile, cliMounts, cwd, env)` with the arguments grouped; note that in the package comment.
  2. Keep host access testable: route `Lstat`, `Readlink`/`EvalSymlinks` and the existence checks of default paths (hidden `/etc` list, `/etc/ssh/ssh_config`, `/lib64` and similar) through a small unexported interface or a root prefix, so unit tests can run on temporary directories without depending on the host's `/etc`.
  3. `allow.go`: `ParseAllow(string) (AllowEntry, error)` and `(AllowEntry) Matches(host string, port int) bool`, plus a list type with `Match(host, port) (AllowEntry, bool)` for `proxy` (009 needs to know which entry matched, for the address-filter exceptions). Handle `host`, `host:port`, IPv4 literals, `[v6]` and `[v6]:port`, case-folding and a trailing dot. Reject empty hosts, ports outside 1 to 65535, and bare IPv6 without brackets if it is ambiguous with a port; record the choice in `DONE.md`.
  4. `env.go`: the safe list (with `LC_*` as a prefix), the masen-set variables, profile names (validated as environment-variable names; an error for masen-set names), and the unset list.
  5. `paths.go`: expand `~` and `~/` (not `~user`), resolve relative paths against `Cwd`, clean; refused destinations (`/`, `/proc` and below, `/dev`, `/tmp`, `/run`, `/run/masen` and below, `/etc/ssh/ssh_config`); duplicate detection on the cleaned paths across both sources.
  6. `symlink.go`: walk every component with `Lstat` from `/`. A symlink lying inside `Cwd` or an `rw` entry (compare cleaned host paths, and the `rw` sources) refuses the entry, naming the symlink and its target. Run it after all `rw` entries are known, so the order of entries doesn't matter.
  7. `build.go`: defaults (including the hidden `/etc` list, expanding `/etc/ssh/ssh_host_*_key` with `filepath.Glob` under the root), replacement of defaults by entries at a default path, socket detection, sorting by depth then path, and rename-protection self-binds for every intermediate folder between a writable parent (`rw` or `overlay`, including the current folder) and a nested mount.
  8. Table-driven tests in `*_test.go` for every Unit-scope item listed above, using `t.TempDir()`. Run Lint and Unit.

#### 003-profile
- **Status:** to do
- **Depends on:** 001-project-skeleton
- **Touches:** internal/profile/
- **Goal:** Locate, check and strictly decode profiles, and provide the profile-folder overlap check.
- **Acceptance criteria:**
  - Location: `$HOME/.config/masen/`. `$HOME` must be absolute. Named profiles are checked against `^[A-Za-z0-9][A-Za-z0-9._-]*$`, and a missing named profile is an error. The default name is `project-<first 32 hex chars of SHA-256 of the physical cwd>.yaml`. A missing default profile means defaults, and the expected path is returned for the summary.
  - File checks on the open descriptor (`O_NOFOLLOW`, `fstat`): regular file, `st_nlink == 1`, owned by the user, `mode & 0022 == 0`.
  - Folder checks from `~/.config/masen` up to `$HOME` (missing folders skipped).
  - Decoding: exactly one YAML document, `KnownFields(true)`, duplicate keys rejected, every value validated (mode set, allow entries, env names).
  - An overlap function takes the current folder and the `rw` mount paths, resolves the profile folder through symlinks as far as it exists, and refuses overlap in either direction, whether or not the folder exists.
  - Every refusal names the path and the fix (`chmod go-w ...`, `chown $USER ...`, "replace the symlink with a regular file", "remove the extra hardlink", "mount ~/.config ro or overlay instead of rw").
  - Imports only the standard library, `go.yaml.in/yaml/v3` and `golang.org/x/sys/unix`.
  - Unit tests cover the profile items of the Unit scope: location, naming and hash; every file and folder check on temporary directories; overlap with the profile folder existing and missing; refusal messages; strict decoding and validation.
- **Tests:** Lint, Unit.
- **Plan:**
  1. Declare plain data types: `Profile` with `Mounts` as an ordered list of `{Path, Mode string}` (decode the `mounts` mapping through a `yaml.Node` so the file order is kept and duplicate keys are rejected), `Allow []string`, `Env []string`. Keep values as strings, so `spec` needs nothing from `profile` (see *Decisions*). Validate them here with local checks: mode in the fixed set (empty means `ro`), allow entries syntactically valid, env names matching `^[A-Za-z_][A-Za-z0-9_]*$`. Deeper allow parsing happens again in `spec`.
  2. `location.go`: `Dir(home string) (string, error)` (absolute `$HOME` required), `Path(home, name string)` with the name regexp, and `DefaultName(physicalCwd string)` (`project-` plus 32 hex chars of SHA-256, `.yaml`). The caller passes the physical cwd; a helper may compute it with `filepath.EvalSymlinks(os.Getwd())`.
  3. `load.go`: `Load(home, name string, cwd string) (Profile, path string, found bool, err error)` or an equivalent result struct. Open with `unix.Open(path, O_RDONLY|O_NOFOLLOW|O_CLOEXEC)`, map `ELOOP` to the symlink refusal, `fstat` the descriptor and apply the four checks, then decode from that same descriptor. A missing named profile is an error; a missing default profile returns `found == false` with the expected path. Check the folders `~/.config/masen`, `~/.config` and `$HOME` with `Lstat`, skipping missing ones. Decide whether a symlinked `~/.config` is refused here or only caught by the overlap check, and record it in `DONE.md`.
  4. Decoding: `yaml.NewDecoder` with `KnownFields(true)`. After the first document, a second `Decode` must return `io.EOF`, otherwise refuse. An empty file means an empty profile.
  5. `overlap.go`: `CheckOverlap(home, cwd string, rwPaths []string) error`. Resolve the profile folder by evaluating symlinks on its longest existing prefix and appending the rest; compare cleaned paths in both directions, with a path-component boundary (so `/home/u/.config/masen2` doesn't match).
  6. Refusal errors as one error type carrying the path and the fix text, so the messages are uniform and testable.
  7. Tests on `t.TempDir()`: each file and folder check (use `os.Link` for hardlinks; for the owner check, test the comparison through an injectable uid, since tests can't `chown` without privileges), symlinks, overlap both ways with the folder existing and missing, location and hash, and decoding errors (unknown field, duplicate key, two documents, bad mode, bad allow, bad env name). Run Lint and Unit.

#### 004-control
- **Status:** to do
- **Depends on:** 001-project-skeleton
- **Touches:** internal/control/
- **Goal:** The `SOCK_SEQPACKET` control channel between host and sandbox: passing connections, signals and the `started` message, with the host side hardened against untrusted input.
- **Acceptance criteria:**
  - Creates the socketpair: the host end has close-on-exec, the sandbox end is inheritable, and a helper sets `FD_CLOEXEC` for `__init`.
  - Sandbox side: `SendConn` (creates a stream socketpair and sends one end with `SCM_RIGHTS`), `SendStarted`, `RecvSignal`.
  - Host side: a `net.Listener` yielding received connections, `SendSignal`, and a way to learn whether `started` arrived.
  - Hardening as in `docs/ARCHITECTURE.md`: `MSG_CMSG_CLOEXEC`; closing the channel on `MSG_CTRUNC`, on anything other than exactly one descriptor, and on unknown or malformed messages; `fstat` plus `SO_DOMAIN`/`SO_TYPE` validation, with invalid descriptors closed and counted as refusals; at most 256 concurrent connections.
  - Imports only the standard library and `golang.org/x/sys/unix`.
  - Integration tests (build tag `integration`) cover the control-channel items of the Integration scope: `started`, descriptor passing, descriptor validation, `MSG_CTRUNC`, the connection cap, signals and malformed input.
- **Tests:** Lint, Unit, Integration.
- **Plan:**
  1. Define the wire format in one file with a short comment: one message per `SOCK_SEQPACKET` packet, a fixed type byte (new connection, `started`, signal) and a fixed-size payload where needed (the signal number as 4 bytes). Anything with the wrong length, an unknown type, or a descriptor on a message that must not carry one is malformed.
  2. `Pair() (host, sandbox *os.File, err error)`: `unix.Socketpair(AF_UNIX, SOCK_SEQPACKET|SOCK_CLOEXEC, 0)`. Both ends start close-on-exec; the sandbox end becomes inheritable when 013 passes it through `exec.Cmd.ExtraFiles` (which `dup2`s it without `FD_CLOEXEC`). Document this. Provide `SetCloexec(fd int) error` for `__init`'s first step.
  3. Host side: wrap the host end with `net.FileConn` into a `*net.UnixConn` and read with `ReadMsgUnix`, so `Close` unblocks a pending read. Size the out-of-band buffer for exactly one descriptor (`unix.CmsgSpace(4)`). Close the channel on `MSG_CTRUNC` or `MSG_TRUNC`, on zero or several descriptors, and on malformed messages; close every descriptor received in a rejected message. Confirm with a test that received descriptors have `FD_CLOEXEC` set (Go's `ReadMsgUnix` passes `MSG_CMSG_CLOEXEC` on Linux); if not, call `recvmsg` through `SyscallConn` with the flag.
  4. Validate each descriptor: `fstat` is a socket, `SO_DOMAIN` is `AF_UNIX`, `SO_TYPE` is `SOCK_STREAM`. Turn valid ones into `net.Conn` with `net.FileConn` and close the original. Count invalid ones as refusals (`Refused() int`).
  5. `Listener` implementing `net.Listener` (`Accept`, `Close`, `Addr`), with a semaphore of 256: a connection that arrives while 256 are open is closed at once and counted as a refusal; each yielded conn releases its slot on `Close` (once). Expose `Started() <-chan struct{}` (closed on `started`, at most once; a second `started` is malformed) and `Done() <-chan struct{}` for the channel closing. `SendSignal(sig unix.Signal) error`.
  6. Sandbox side: a `Sandbox` type around the sandbox end with `SendConn() (net.Conn, error)` (creates a stream socketpair, sends one end, closes it locally, returns the other as a `net.Conn`), `SendStarted() error`, and `RecvSignal() (unix.Signal, error)` (returns an error when the channel closes, which `__init` uses to kill the program).
  7. Integration tests (`//go:build integration`) over a real `Pair`: `started`, descriptor passing with data both ways, a non-socket descriptor and a datagram socket refused, two descriptors in one message, a forced `MSG_CTRUNC`, malformed and unknown messages, the 256 cap and slot release, and signals. Write raw messages with `unix.Sendmsg` for the hostile cases. Run Lint, Unit and Integration.

#### 005-term
- **Status:** to do
- **Depends on:** 001-project-skeleton
- **Touches:** internal/term/
- **Goal:** The host-side pseudo-terminal relay, so that no host terminal descriptor enters the sandbox.
- **Acceptance criteria:**
  - Opens a pseudo-terminal through `/dev/ptmx` with `x/sys/unix` when any of stdin, stdout or stderr is a terminal. It returns the slave to use in place of each terminal descriptor, and leaves non-terminal descriptors unchanged.
  - Raw mode on stdin when it is a terminal (`x/term`). Copies both ways. Sets the window size at start and on every `SIGWINCH`.
  - At the end of a run: stops copying, waits about 100 ms, flushes pending host input (`TCIFLUSH`), then restores the terminal. Restoring is safe to call on every exit path, including panics and fatal signals (the caller arranges the signal handling; `term` provides an idempotent `Restore`).
  - Imports only the standard library, `golang.org/x/term` and `golang.org/x/sys/unix`.
  - Integration tests cover pseudo-terminal allocation, raw mode, window size and the input flush at the end.
- **Tests:** Lint, Unit, Integration.
- **Plan:**
  1. Take the host descriptors as parameters (for example `Start(stdin, stdout, stderr *os.File) (*Relay, error)`), never `os.Stdin` directly, so tests can pass the slave of their own pseudo-terminal as a fake host terminal. CI has no terminal.
  2. `openPTY() (master, slave *os.File, err error)` with `unix.Open("/dev/ptmx", O_RDWR|O_NOCTTY|O_CLOEXEC)`, `unix.IoctlSetPointerInt(fd, TIOCSPTLCK, 0)` to unlock, `TIOCGPTN` for the number, and open `/dev/pts/N` with `O_NOCTTY`. Check the ioctl names against `x/sys/unix` v0.41.0.
  3. `Relay` exposes `Stdin()`, `Stdout()`, `Stderr()`: the slave for each terminal descriptor, the original otherwise. If none is a terminal, `Start` returns a relay that does nothing, so callers have one code path.
  4. Raw mode with `term.MakeRaw` on stdin only when it is a terminal. Copy host to master and master to the host output in two goroutines. Copy the window size from the host terminal (the first terminal among stdin, stdout, stderr) at start and on each `SIGWINCH` (`signal.Notify`), using `TIOCGWINSZ`/`TIOCSWINSZ`.
  5. `Stop()`: stop copying host input (close or deadline the master read side, and stop reading stdin without closing the host's stdin), wait about 100 ms, `unix.IoctlSetInt(fd, TCFLSH, TCIFLUSH)` on the host terminal, then `Restore()`. `Restore()` is idempotent (`sync.Once`) and safe from a signal handler goroutine or a deferred recover. Note in the package comment that the caller (013) owns the signal handling and must call `Restore` on fatal signals.
  6. Integration tests (`//go:build integration`): open a pseudo-terminal pair as the fake host terminal, start the relay on its slave, and check from the test side: a slave is allocated and non-terminal descriptors pass through, raw mode is set and restored (compare `termios`), the window size is copied at start and after a resize plus `SIGWINCH`, bytes flow both ways, and input written to the fake host terminal after `Stop` begins is discarded. Run Lint, Unit and Integration.

#### 006-connect
- **Status:** to do
- **Depends on:** 001-project-skeleton
- **Touches:** internal/connect/
- **Goal:** Replace the stub with the `__connect HOST PORT` SSH helper.
- **Acceptance criteria:**
  - `Main` connects to `127.0.0.1:3128`, sends `CONNECT HOST:PORT HTTP/1.1`, requires a `200`, and then copies stdin and stdout to and from the tunnel until both sides close.
  - On a refusal or any other non-200 answer, it prints the proxy's reason (escaped if it isn't printable) to stderr and exits 1. Wrong arguments exit 125 with a usage line.
  - The proxy address can be injected for tests. The production address stays `127.0.0.1:3128`.
  - Imports only the standard library.
  - Integration tests run against a test `CONNECT` server on loopback: a successful tunnel and a 403 refusal. The test against the real proxy comes in 013-hostrun-run.
- **Tests:** Lint, Unit, Integration.
- **Plan:**
  1. Replace `internal/connect/connect.go`. Keep `Main(args []string) int` as the entry point (`cmd/masen` passes the full `os.Args`, so `args[1]` is `__connect` and the host and port are `args[2]` and `args[3]`). Add an internal `run(args, stdin, stdout, stderr, proxyAddr) int` for tests.
  2. Validate the port (1 to 65535) and the host (non-empty, no spaces or control characters). Wrap an IPv6 host in brackets with `net.JoinHostPort`.
  3. Dial the proxy, write `CONNECT host:port HTTP/1.1\r\nHost: host:port\r\n\r\n`, and read the answer with `bufio.Reader` and `http.ReadResponse`. On `200`, first write any bytes already buffered in the reader to stdout, then copy both ways. When stdin reaches EOF, `CloseWrite` the TCP connection; finish when the tunnel side reaches EOF.
  4. On a non-200 answer, read at most one short line of the body, escape non-printable bytes (`\xNN`), print `masen: <status>: <reason>` to stderr and exit 1. A proxy that can't be reached also exits 1, with the error.
  5. Unit tests for argument checks and escaping. Integration tests (`//go:build integration`) with a small loopback `CONNECT` server: a tunnel to an echo server (including data sent right after the `200` in the same packet), and a `403` with its reason. Run Lint, Unit and Integration.

### P3

#### 007-summary
- **Status:** to do
- **Depends on:** 002-spec
- **Touches:** internal/summary/
- **Goal:** Print the vision's warning verbatim and the per-run summary, and after the run the escaped, capped list of refused requests.
- **Acceptance criteria:**
  - Warning text exactly as in `docs/VISION.md`.
  - The summary shows:
    - the profile path, or "none, defaults" with the expected path
    - mounts with mode and origin, command-line mounts marked, replaced defaults marked, `rw` and sockets highlighted, built-in hides listed compactly
    - allowed hosts and ports
    - environment names, with unset ones marked and secret-looking names highlighted
  - Every string from the sandbox or the profile is escaped (`\xNN`, `\u{...}`).
  - Colour only when stderr is a terminal and `NO_COLOR` is unset or empty, with hand-written escape codes.
  - The refusal list takes the proxy's refusal records (at most 100 distinct entries plus a count of the rest). Its input type is declared in `summary` or `spec`, so `summary` doesn't import `proxy`.
  - Unit tests cover summary rendering, highlighting, escaping, the refusal-list cap and `NO_COLOR`.
- **Tests:** Lint, Unit.

#### 008-bwrap
- **Status:** to do
- **Depends on:** 002-spec
- **Touches:** internal/bwrap/
- **Goal:** Turn a `Spec` into the `bwrap` argument list and extra descriptors, print it shell-quoted for `--dry-run`, and check bubblewrap's version and setuid bit.
- **Acceptance criteria:**
  - `Args(spec)` emits the fixed options (`--unshare-all --die-with-parent --new-session --clearenv`, `--setenv`, `--chdir`). It maps every mode as in the table in `docs/ARCHITECTURE.md`, including `--bind-data`/`--ro-bind-data` descriptors for file `overlay` and `hide`. It uses `--tmpfs`, `--dev` and `--proc` for the special folders, and `--bind P P` for rename protection. It emits all `--remount-ro` last, deepest first. The command is `/run/masen/masen __init -- <binary> [args...]`.
  - The generated `/etc/ssh/ssh_config` content (the `Host *` / `ProxyCommand` block followed by the host file) is produced and passed as a data descriptor when the host has the file.
  - `Shell(argv)` shell-quotes the command and uses `<fd N>` placeholders.
  - `CheckVersion(needOverlay)` requires 0.11.0 or newer and a non-setuid binary when `needOverlay` is set, and does nothing otherwise. The kernel check (5.11 or newer) lives here or in `hostrun`; the choice is recorded in `DONE.md`.
  - Unit tests cover argument generation, including the `--remount-ro` order and the version parsing.
- **Tests:** Lint, Unit.

#### 009-proxy
- **Status:** to do
- **Depends on:** 002-spec, 004-control
- **Touches:** internal/proxy/
- **Goal:** The host-side filtering HTTP/1.1 proxy served on the control listener.
- **Acceptance criteria:**
  - The allowlist is checked before any resolution. Unlisted names never reach the resolver, which is an injectable interface.
  - `CONNECT`: resolve, filter addresses, dial the checked IP with a 10-second timeout, answer `200`, copy both ways.
  - Plain HTTP: `httputil.ReverseProxy` with `Rewrite`. The outgoing `Host` is always the checked host and port. The transport dials only the checked IP, uses no proxy, drops hop-by-hop and `Proxy-*` headers, and uses `FlushInterval: -1`.
  - The full address-filter table, including embedded IPv4 in IPv4-mapped, NAT64 and 6to4 addresses. Teredo is refused. Exceptions apply only when the matching entry names that host or address.
  - Every other method or scheme, and every refused host, port or address, gets `403` with a one-line plain-text reason. Refusals are recorded (at most 100 distinct plus a count) and nothing is printed during the run.
  - `New(allowlist, resolver)`, `Serve(net.Listener)`, `Refused()`.
  - Unit tests: the address-filter table and the "never resolved" property. Integration tests: `CONNECT` and plain HTTP against loopback test servers, the outgoing `Host`, the address filter, and DNS rebinding with an injected resolver.
- **Tests:** Lint, Unit, Integration.

#### 010-sandboxinit
- **Status:** to do
- **Depends on:** 004-control
- **Touches:** internal/sandboxinit/
- **Goal:** Replace the stub with `__init`: hardening, controlling terminal, relay on `127.0.0.1:3128`, starting the program, signals and exit codes.
- **Acceptance criteria:**
  - Its first steps set `FD_CLOEXEC` on the control descriptor and `PR_SET_DUMPABLE` to 0.
  - It makes a given pseudo-terminal slave the controlling terminal (`TIOCSCTTY`).
  - It listens on `127.0.0.1:3128` and hands each connection over through `control.SendConn`. The relay is an exported or internal function that can be called with any listener, so 013-hostrun-run can test it against the proxy.
  - It sends `started` after its own setup succeeds and before it looks up the program. A setup failure exits without `started`.
  - It looks the program up on the sandbox `PATH` and starts it in its own process group, as the foreground group when there is a terminal. Not found exits 127, not executable exits 126, killed by signal N exits 128+N, otherwise it exits with the program's exit code.
  - It delivers signals from the host to the program's process group, and kills the program when the control channel closes.
  - The argument format `__init -- <binary> [args...]` matches 008-bwrap. How the control descriptor number and the terminal are passed is documented in the package comment.
  - Integration tests run `__init` logic in-process or as a child process (no bubblewrap): `started`, exit-code mapping, signal delivery, and the program being killed when the channel closes.
- **Tests:** Lint, Unit, Integration.

### P4

#### 011-hostrun-cli
- **Status:** to do
- **Depends on:** 002-spec, 003-profile, 007-summary, 008-bwrap
- **Touches:** internal/hostrun/ (all files except those added by 013-hostrun-run), go.mod (removing `// indirect` comments only)
- **Goal:** Host-side flag parsing, all checks and refusals, the summary, and `--dry-run`. Everything up to the point where the sandbox would start.
- **Acceptance criteria:**
  - `flag` with `ContinueOnError`. `--profile`, repeatable `--mount PATH[:mode]` (mode parsed from after the last `:` only if valid, default `ro`) and `--dry-run`. Parsing stops at the first argument that isn't an option. `-h`/`--help` exits 0. Usage errors exit 125.
  - Refuses unsafe current folders (`$HOME` and its ancestors, `/`, `/usr`, `/etc`, `/proc`, `/dev`, `/sys`, `/run`, `/tmp`) and a resolved `bwrap` or masen executable inside the current folder or an `rw` mount. Each refusal names the path and the fix.
  - Loads the profile (003), builds the `Spec` (002), runs the profile-folder overlap check after the mounts are resolved, and runs the `overlay` checks (bubblewrap version, setuid, kernel 5.11 or newer) only when `overlay` is used.
  - Prints the warning and summary (007). `--dry-run` runs every check, prints the `bwrap` command line (008 `Shell`), and exits 0, or 125 on a refusal.
  - Without `--dry-run`, it hands the checked `Spec` and the `bwrap` arguments to a single run entry point that 013 implements. Until then, that entry point returns 125 with "not implemented".
  - Unit tests cover flag handling and exit codes, `--mount` parsing and merging, duplicates between the profile and the command line, command-line mounts hitting the overlap and refused-executable checks, unsafe current folders, replaceable executables, and the current-folder checks still applying with `.: ro` and `.: overlay`.
  - `go.mod` no longer marks the three modules `// indirect` (001 left them so, because no package imported them yet). By this point `profile`, `term` and `control` import all three, so `go mod tidy` must only drop those comments: no version, `go` line or `go.sum` change. If it changes anything else, revert and record it under *Deviations*.
- **Tests:** Lint, Unit.

### P5

#### 013-hostrun-run
- **Status:** to do
- **Depends on:** 011-hostrun-cli, 004-control, 005-term, 006-connect, 009-proxy, 010-sandboxinit
- **Touches:** internal/hostrun/run.go and internal/hostrun/run_*_test.go (new files), internal/hostrun/relay_integration_test.go, e2e/harness_test.go, e2e/smoke_test.go, .github/workflows/ci.yml
- **Goal:** Run the sandbox for real: control socketpair, proxy, pseudo-terminal, `bwrap` in its own process group, signal forwarding, setup-failure detection, exit codes, and the refused-request list. Also set up the end-to-end harness and the CI `e2e` job.
- **Acceptance criteria:**
  - Implements the run entry point from 011. It starts `bwrap` with the extra descriptors and `Setpgid`, and forwards `SIGINT`, `SIGTERM`, `SIGHUP` and `SIGQUIT` over the control channel.
  - If `bwrap` exits before `started`, the exit code is 125 and `bwrap`'s error output is shown. Otherwise masen exits with the exit code from `__init`.
  - The terminal is restored on every exit path, and the refused requests are printed after the run.
  - Integration test: the relay (010) and `__connect` (006) against the real proxy (009) over a control socketpair, without bubblewrap.
  - `e2e/harness_test.go`:
    - builds the binary into a temporary folder outside every test project
    - provides a temporary `HOME` and profile folder with correct permissions, and helpers to run masen and to compare host folder listings before and after
    - fails with a clear message if `bwrap` or unprivileged user namespaces are missing
    - provides a skip helper for `overlay` when bubblewrap is older than 0.11.0. The skip happens in CI (Ubuntu's older bubblewrap) only. The development machine has bubblewrap 0.12.0, so `overlay` tests run and must pass locally, and `DONE.md` records the local result.
  - `e2e/smoke_test.go`: a sandboxed `true` and `false` exit 0 and 1, a missing program exits 127, and a forced `bwrap` setup failure exits 125.
  - `.github/workflows/ci.yml` gains the `e2e` job (apt `bubblewrap curl git openssh-client`, the AppArmor sysctl, the End-to-end command).
- **Tests:** Lint, Vulnerabilities, Unit, Integration, End-to-end, Cross-build.

#### 012-user-docs
- **Status:** to do
- **Depends on:** 011-hostrun-cli
- **Touches:** README.md
- **Goal:** User documentation as required by *Runtime and deployment* in `docs/ARCHITECTURE.md`.
- **Acceptance criteria:**
  - `README.md` covers:
    - the warning, stated prominently
    - the name's story, opening with Lucknor's full epigraph and the sentence from `docs/VISION.md`
    - installation outside any project folder, plus build commands and requirements
    - the CLI (`--profile`, `--mount`, `--dry-run`), the exit codes and the reserved names `__init`/`__connect`
    - profile format and location, required permissions and the `chmod`/`chown` fixes
    - the default view, mount modes, default-path replacement and refused paths
    - the network allowlist, and how ssh finds host keys (`known_hosts`)
    - the threat model and known limitations, including terminal escape sequences and the advice to disable OSC 52
  - Statements match the implemented behaviour on `main` at the time of writing.
- **Tests:** Lint (no code change expected).

### P6

#### 014-e2e-filesystem
- **Status:** to do
- **Depends on:** 013-hostrun-run
- **Touches:** e2e/filesystem_test.go
- **Goal:** End-to-end coverage of the filesystem view.
- **Acceptance criteria:** End-to-end tests cover:
  - the default view
  - every mount mode from the profile and from `--mount`, with nested overrides, and missing-path and duplicate-destination errors
  - rename protection
  - hidden `/etc` files
  - an empty, discarded home folder
  - entries at default paths (`$HOME: ro`, and `.: overlay` leaving the host folder unchanged)
  - refused mount paths exiting 125 before any sandbox starts, while `/dev/null` `ro` and paths below `/run` and `/tmp` work
  - the symlink check (planted `.git/hooks` and `secrets` symlinks refused with the symlink and its target named; a dotfiles `~/.gitconfig` symlink works)
  - no host files or folders created (listing comparison)

  `overlay` cases skip on bubblewrap older than 0.11.0 (CI only). They run and must pass locally on the development machine (bubblewrap 0.12.0). Any bug found in a component is fixed in this feature only if the fix is small, and recorded under *Deviations*. Otherwise it goes under *Follow-ups*.
- **Tests:** Lint, End-to-end.

#### 015-e2e-network
- **Status:** to do
- **Depends on:** 013-hostrun-run
- **Touches:** e2e/network_test.go
- **Goal:** End-to-end coverage of network isolation and the proxy.
- **Acceptance criteria:** End-to-end tests, offline, against loopback test servers that the test profiles allow explicitly, cover:
  - allowlisted HTTP and HTTPS through the proxy with curl and git
  - the ssh `ProxyCommand` route (`ssh -G` and a tunnel to a local test server)
  - refusals of other hosts, ports and internal addresses
  - no DNS and no direct connections
  - host abstract Unix sockets being unreachable

  The same rule as in 014 applies to component bugs.
- **Tests:** Lint, End-to-end.

#### 016-e2e-process-terminal
- **Status:** to do
- **Depends on:** 013-hostrun-run
- **Touches:** e2e/process_test.go
- **Goal:** End-to-end coverage of environment, exit codes, signals, the terminal and `--dry-run`.
- **Acceptance criteria:** End-to-end tests cover:
  - the environment being empty apart from the safe list and the profile's names
  - exit codes, including 128+N, and signal forwarding
  - pseudo-terminal behaviour and `TIOCSTI` containment
  - `--dry-run`, including refusals during a dry run

  The same rule as in 014 applies to component bugs.
- **Tests:** Lint, End-to-end.

#### 017-e2e-refusals
- **Status:** to do
- **Depends on:** 013-hostrun-run
- **Touches:** e2e/refusals_test.go
- **Goal:** End-to-end coverage of profile and current-folder refusals.
- **Acceptance criteria:**
  - End-to-end tests cover profile refusals (symlink, hardlink, ownership, permissions, the profile folder inside the current folder or an `rw` mount) and unsafe current folders, all exiting 125 with the path and the fix named.
  - If a case such as a foreign owner can't be set up without privileges, the test skips with a message, and the gap is recorded under *Deviations*.
  - The same rule as in 014 applies to component bugs.
- **Tests:** Lint, End-to-end.

## Decisions
- **`go.mod` and `go.sum` are written once, by 001.** All three allowed modules are pinned up front, so no later feature edits these shared files. Later features must not run `go mod tidy` or change module versions. If one has to, it records this under *Deviations*. Because nothing imported them yet, 001 left the three `require` lines marked `// indirect`. The Planner checked on 2026-12-05, on 001's branch, that a package importing all three builds and vets without any change to `go.mod` or `go.sum` (`go.sum` already has the full module hashes), and that `go mod tidy` then only removes the `// indirect` comments. That cosmetic cleanup is done once, by 011-hostrun-cli, which is alone in P4 when all three are imported.
- **Go version: `go 1.24.0` floor in `go.mod`, current stable Go for building and CI.** The floor matches Debian 13's Go, as `docs/ARCHITECTURE.md` requires. So the modules are pinned to the newest versions that still declare `go 1.24.0` (x/sys v0.41.0, x/term v0.40.0, yaml v3.0.6; checked on 2026-12-05), because the latest x/sys and x/term need Go 1.26. CI uses `go-version: stable`, not the floor. Reasons: the latest `govulncheck` (x/vuln v1.10.0) needs Go 1.26, and govulncheck reports standard-library vulnerabilities of the Go it runs with, so a CI pinned to Go 1.24.0 would fail the Vulnerabilities scope on long-fixed issues. Locally, developers use go1.27.4. Nothing in CI checks the floor itself; the pinned module versions keep it honest. Revisit this when the architecture changes the Go version.
- **`spec` and `profile` don't import each other.** Each declares its own plain data types, and `hostrun` maps profile data to `spec` input. This keeps both dependency lists exactly as in `docs/ARCHITECTURE.md` and lets them be built in parallel.
- **Stub role packages in 001.** `cmd/masen` is written once, and 006, 010 and 011 replace their stubs without touching it.
- **`hostrun` is split** into 011 (CLI, checks, dry-run) and 013 (the real run). 013 adds new files to the package and must not rewrite 011's files beyond calling the run entry point.
- **End-to-end tests come after the components**, split by topic into separate files (014 to 017). Each relies on the harness from 013 and adds its own helpers in its own file.
- **Ids are numbered by creation, not by priority.** 012-user-docs and 013-hostrun-run are both P5.

## Closed features
- 001-project-skeleton: done (merged in c18696d)
