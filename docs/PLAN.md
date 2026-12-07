# Plan

## Open features

### P4

#### 011-hostrun-cli
- **Status:** to do
- **Depends on:** 002-spec, 003-profile, 007-summary, 008-bwrap, 019-profile-ipv6-brackets
- **Touches:** internal/hostrun/ (`hostrun.go` and new files, including the `run.go` stub that 013 later replaces), go.mod (removing `// indirect` comments only)
- **Goal:** Host-side flag parsing, all checks and refusals, the summary, and `--dry-run`. Everything up to the point where the sandbox would start.
- **Acceptance criteria:**
  - `flag` with `ContinueOnError`. `--profile`, repeatable `--mount PATH[:mode]` (mode parsed from after the last `:` only if valid, default `ro`) and `--dry-run`. Parsing stops at the first argument that isn't an option. `-h`/`--help` exits 0. Usage errors exit 125.
  - Refuses unsafe current folders (`$HOME` and its ancestors, `/`, `/usr`, `/etc`, `/proc`, `/dev`, `/sys`, `/run`, `/tmp`) and a resolved `bwrap` or masen executable inside the current folder or an `rw` mount. Each refusal names the path and the fix.
  - Loads the profile (003), builds the `Spec` (002), runs the profile-folder overlap check after the mounts are resolved, and runs the `overlay` checks (bubblewrap version, setuid, kernel 5.11 or newer; 008 `NeedsOverlay` and `CheckVersion`) only when `overlay` is used, which includes self-binds under an `overlay` parent.
  - Maps the profile data into `spec.Input` (see *Decisions*, "`spec` and `profile` don't import each other"): the profile's mounts in file order to `Input.Profile`, the `--mount` entries to `Input.CLI`, `Allow` and `Env` names to `Input.Allow` and `Input.EnvKeys`, the physical current folder (`profile.PhysicalCwd`) to `Input.Cwd`, the full host environment (`os.Environ()`, which carries `HOME`) to `Input.Env`, and the resolved masen executable (`os.Executable` plus `EvalSymlinks`) to `Input.Masen`.
  - The `rw` paths for the overlap and refused-executable checks are the current folder plus the `Source` of every `Spec.Mounts` entry with mode `rw` (self-binds included). The resolved `bwrap` comes from 008 `Lookup`.
  - A profile `allow` entry with a bare IPv6 address (such as `::1`) is refused by the profile check (019) with the profile's path. A unit test confirms that this exits 125 with that message, and a bare IPv6 address in an allow entry never reaches `spec`.
  - It doesn't bump any module version (see *Decisions*, GO-2026-5024, and *Vulnerability findings* in `docs/ARCHITECTURE.md`).
  - Prints the warning and summary (007), with colour decided by `summary.UseColor(<stderr is a terminal>, os.Getenv("NO_COLOR"))`. `--dry-run` runs every check, prints the `bwrap` command line (008 `Shell`), and exits 0, or 125 on a refusal.
  - Without `--dry-run`, it hands the checked `Spec`, the resolved `bwrap` path, the `bwrap` arguments and 008's data descriptors to a single run entry point in `internal/hostrun/run.go`, which 013 replaces. Until then, the stub closes the descriptors and returns 125 with "not implemented".
  - Unit tests cover flag handling and exit codes, `--mount` parsing and merging, duplicates between the profile and the command line, command-line mounts hitting the overlap and refused-executable checks, unsafe current folders, replaceable executables, and the current-folder checks still applying with `.: ro` and `.: overlay`.
  - `go.mod` no longer marks the three modules `// indirect` (001 left them so, because no package imported them yet). By this point `profile`, `term` and `control` import all three, so `go mod tidy` must only drop those comments: no version, `go` line or `go.sum` change. If it changes anything else, revert and record it under *Deviations*. (The Planner ran `go mod tidy -diff` on `main` at d5d9f99 on 2026-12-07: it removes only the three comments and leaves `go.sum` unchanged.)
- **Tests:** Lint, Vulnerabilities (because `go.mod` changes), Unit.
- **Plan:**
  1. Structure for testing. `Main(args []string) int` builds a real `deps` value and calls `main(args, d deps) int`. `deps` holds everything that touches the host outside the file system: `getenv`, `environ`, `physicalCwd` (`profile.PhysicalCwd`), `executable` (`os.Executable` plus `filepath.EvalSymlinks`), `lookupBwrap` (`bwrap.Lookup`), `checkVersion` (`bwrap.CheckVersion`), `stderrIsTerminal bool`, `stdout`/`stderr io.Writer`, and `run func(runConfig) int`. Unit tests replace them, so no subprocess runs and no real `bwrap` is needed. For `stderrIsTerminal`, use `golang.org/x/term`'s `IsTerminal` (see *Decisions*, "`hostrun` uses `x/term` for one terminal check").
  2. `flags.go`: `flag.NewFlagSet("masen", flag.ContinueOnError)` with output to `io.Discard`, and the usage text printed by masen itself. `--profile` (string), `--mount` (a `flag.Value` that appends raw strings) and `--dry-run` (bool). `flag.ErrHelp` prints usage to stdout and exits 0. Any other parse error, an empty `--mount` value, or no program after the options prints the error and usage to stderr and exits 125. `parseMount(v string) spec.MountEntry`: if the text after the last `:` is non-empty and `spec.ParseMode` accepts it, it is the mode and the text before is the path; otherwise the whole value is the path with mode `ro`. Note: `spec.ParseMode("")` returns `ro`, so the empty suffix of `path:` must be checked explicitly and keeps the whole value as the path.
  3. `checks.go`, every refusal as a `*profile.Refusal` (path, problem, fix), printed as one line `masen: <error>` and exiting 125:
     - `checkCwd(cwd, home string)`: refuse when the physical current folder equals `/`, `/usr`, `/etc`, `/proc`, `/dev`, `/sys`, `/run` or `/tmp`, or equals `$HOME` or one of its ancestors. Compare against both the cleaned `$HOME` and its `EvalSymlinks` result (when that succeeds). Fix: "run masen from a project folder".
     - `checkExecutable(name, path, cwd string, rw []string)`: refuse when `path` equals or lies below `cwd` or any `rw` path (whole path components, not string prefixes). Fix: "install <name> outside the project folder and every rw mount, for example in ~/.local/bin".
     - `rwPaths(cwd string, s spec.Spec) []string`: the current folder, then the `Source` of every mount with mode `rw`, self-binds included. The current folder is always in the list, even when `.: ro` or `.: overlay` replaces its mode.
  4. `hostrun.go`, the order of `main`:
     1. Parse flags.
     2. `home := getenv("HOME")`. When `--profile` is given, check it early with `profile.Path(home, name)`: an invalid name is a usage error (125 with usage); a relative or empty `HOME` is a 125 error.
     3. `cwd := physicalCwd()`; `checkCwd`.
     4. `profile.Load(home, name, cwd)`.
     5. `masen := executable()`.
     6. Map into `spec.Input` as in the acceptance criteria (profile `Mode` strings converted with `spec.Mode`), then `spec.Build`.
     7. `rw := rwPaths(cwd, spec)`; `profile.CheckOverlap(home, cwd, rw)`.
     8. `bwrapPath := lookupBwrap()`; `checkExecutable` for `bwrap` and for masen.
     9. `checkVersion(bwrapPath, bwrap.NeedsOverlay(spec))`.
     10. `bwrap.Args(spec, cwd, program)`.
     11. `summary.Print(stderr, summary.Info{ProfilePath: res.Path, ProfileFound: res.Found, Spec: spec}, color)`.
     12. `--dry-run`: close the descriptors, print `bwrap.Shell(argv)` on its own line to stderr after the summary, and return 0. Otherwise return `run(runConfig{...})`.

     Any error in steps 2 to 10 prints one line and returns 125, before the summary. Descriptors from step 10 are closed on every path that doesn't hand them to `run`.
  5. `run.go`: `type runConfig struct { Bwrap string; Argv []string; Files []*os.File; Spec spec.Spec; Color bool }` with a comment that `run` owns `Files` and must close them, and the stub `func run(cfg runConfig) int` that closes `Files`, prints `masen: running the sandbox is not implemented yet` and returns 125. Keep `runConfig` and `run` in this file only, so 013 replaces exactly this file.
  6. Unit tests (`hostrun_test.go`, `flags_test.go`, `checks_test.go`) with temporary folders: `HOME` and a project folder from `t.TempDir()` (the profile folder created with 0700), a fake masen and `bwrap` path outside both, `checkVersion` recording its `needOverlay` argument, and a recording `run`. Cover:
     - `-h` and `--help` exit 0 with usage on stdout; an unknown option, a missing program, an empty `--mount` and a bad `--profile` name exit 125; options after the program are passed to it unchanged (`masen true --dry-run` runs `true --dry-run`)
     - `parseMount`: `a`, `a:rw`, `a:hide`, `a:overlay`, `a:ro`, `a:b` (whole path), `a:b:rw`, `a:` (whole path)
     - command-line mounts merged with the profile's and marked as command-line origin; a duplicate between the profile and `--mount` exits 125
     - unsafe current folders (`$HOME`, its parent, a symlink to `$HOME`) exit 125; a folder below `$HOME` is accepted. `/`, `/usr`, `/tmp` and the rest are tested on `checkCwd` directly.
     - a fake masen or `bwrap` inside the project folder, or inside an `rw` mount from the profile or from `--mount`, exits 125 naming the path; with `.: ro` and with `.: overlay` the check still applies to the project folder
     - `--mount ~/.config:rw` (and an `rw` profile entry over the profile folder) hits the overlap check, also with `.: ro`
     - `checkVersion` called with `needOverlay` false by default, and true for `--mount <dir>:overlay` and for a nested entry under an `overlay` folder
     - a profile with `allow: ['::1']` exits 125 with the profile's path and "brackets"
     - `--dry-run` exits 0, prints the warning, the summary and a line starting with `bwrap `, and never calls `run`; a refusal during `--dry-run` exits 125
     - without `--dry-run`, `run` receives the resolved `bwrap` path, the arguments and the descriptors; the real stub returns 125 with "not implemented"
     - `NO_COLOR` and `stderrIsTerminal` decide colour (no escape codes when stderr isn't a terminal)
  7. Run `go mod tidy` and check that `git diff -- go.mod go.sum` shows only the three removed `// indirect` comments. Run Lint, Vulnerabilities and Unit.

#### 020-profile-ipv6-zone
- **Status:** to do
- **Depends on:** 019-profile-ipv6-brackets
- **Touches:** internal/profile/profile.go, internal/profile/profile_test.go
- **Goal:** Make profile validation refuse a bracketed IPv6 address with a zone (`[fe80::1%eth0]`), which `spec.ParseAllow` already refuses, so the error comes from the profile check with the profile's path (019's follow-up).
- **Acceptance criteria:**
  - `validAllow` refuses `[fe80::1%eth0]` and `[fe80::1%eth0]:443` with a message that IPv6 zones are not allowed. The error returned by `Load` names the profile's path.
  - Every other entry keeps its current result; `TestAllowAgreesWithSpec` includes both zone entries and passes.
  - The package still doesn't import `internal/spec` (only the test file does). No change to `go.mod` or `go.sum`.
- **Tests:** Lint, Unit.
- **Plan:**
  1. In `validAllow`'s bracket branch, refuse when `a.Zone() != ""` with `errors.New("IPv6 zones like %eth0 are not allowed in allow entries")`, before the existing `Is6` check message. Leave the other branches unchanged.
  2. In `profile_test.go`, add `[fe80::1%eth0]` and `[fe80::1%eth0]:443` to `TestAllowAgreesWithSpec`, and add a `Load` case with `allow: ['[fe80::1%eth0]']` whose error contains the profile path.
  3. Run Lint and Unit.

### P5

#### 013-hostrun-run
- **Status:** to do
- **Depends on:** 011-hostrun-cli, 004-control, 005-term, 006-connect, 009-proxy, 010-sandboxinit
- **Touches:** internal/hostrun/run.go (replaces 011's stub), internal/hostrun/run_*_test.go and internal/hostrun/relay_integration_test.go (new files), internal/sandboxinit/controlfd_test.go (new, test only), e2e/harness_test.go, e2e/smoke_test.go, .github/workflows/ci.yml
- **Goal:** Run the sandbox for real: control socketpair, proxy, pseudo-terminal, `bwrap` in its own process group, signal forwarding, setup-failure detection, exit codes, and the refused-request list. Also set up the end-to-end harness and the CI `e2e` job.
- **Acceptance criteria:**
  - Implements the run entry point from 011 by replacing `internal/hostrun/run.go` (`runConfig` and `run`). It doesn't change 011's other files. It starts `bwrap` with the extra descriptors and `Setpgid`, and forwards `SIGINT`, `SIGTERM`, `SIGHUP` and `SIGQUIT` over the control channel.
  - Descriptors (see *Decisions*, "Descriptor numbers in the sandbox"): the sandbox end from `control.Pair` is `ExtraFiles[0]` (fd 3 in `bwrap` and `__init`; `ExtraFiles` clears its close-on-exec flag), followed by 008's data descriptors in order (fd 4 and up): `ExtraFiles = [control, files...]`. The parent closes its copies of all of them once `bwrap` has started, and on every error path before that.
  - A test in `internal/sandboxinit/controlfd_test.go` (package `sandboxinit`, importing `internal/bwrap` in the test only) checks that `controlFD == bwrap.ControlFD`. `controlFD` is unexported, so the check can't live in `hostrun`.
  - The host side of the control channel is `control.NewListener` on the host end; `proxy.Serve` runs on it; `Started()` decides between setup failure and the program's exit code. After `bwrap` exits, `run` calls the proxy's `Close()` (which also closes open `CONNECT` tunnels; `Serve` then returns `http.ErrServerClosed`, which is not an error) before reading `Refused()`.
  - `term.Relay.Restore` is called on every exit path, including fatal signals and a deferred recover (005 leaves the signal handling to the caller).
  - The refusal list passed to 007's `PrintRefusals` maps each `proxy.Refusal` to a `summary.Refusal` field by field, passes the proxy's `others` count, and adds the control channel's refused-descriptor count (`Listener.Refused()`) as one entry with reason "refused descriptor from the sandbox" (or adds it to `others`, if the Developer finds that clearer; record which). The colour flag is the one 011 computed with `summary.UseColor`. Resolver and dial failures answer `502` in 009 and are not refusals, so they don't appear in the list.
  - If `bwrap` exits before `started`, the exit code is 125 and `bwrap`'s error output is shown. Otherwise masen exits with the exit code from `__init`.
  - The terminal is restored on every exit path, and the refused requests are printed after the run.
  - Integration test: `sandboxinit.Relay` (010) and `__connect` (006) against the real proxy (009) over a control socketpair, without bubblewrap. It covers a `CONNECT` through the relay to an allowed loopback server (allowed by IP literal), a refused request (`403`, recorded in `Refused()`), and the proxy's `Close()` ending an open tunnel.
  - `e2e/harness_test.go`:
    - builds the binary into a temporary folder outside every test project
    - provides a temporary `HOME` and profile folder with correct permissions, and helpers to run masen and to compare host folder listings before and after
    - fails with a clear message if `bwrap` or unprivileged user namespaces are missing
    - provides a skip helper for `overlay` when bubblewrap is older than 0.11.0. The skip happens in CI (Ubuntu's older bubblewrap) only. The development machine has bubblewrap 0.12.0, so `overlay` tests run and must pass locally, and `DONE.md` records the local result.
  - `e2e/smoke_test.go`: a sandboxed `true` and `false` exit 0 and 1, a missing program exits 127, and a forced `bwrap` setup failure exits 125. One run of `true` with a pseudo-terminal on stdin, stdout and stderr (opened by the test) exits 0, not 125: `__init` exits 125 when `TIOCSCTTY` fails and the terminal isn't already its controlling terminal (010's deviation), which would break every terminal session under bubblewrap. If it fails, the test stays (failing), and the Developer records the error output under *Follow-ups* instead of changing `internal/sandboxinit/` outside its test file, so the Planner plans a fix.
  - `.github/workflows/ci.yml` gains the `e2e` job (apt `bubblewrap curl git openssh-client`, the AppArmor sysctl, the End-to-end command).
- **Tests:** Lint, Vulnerabilities, Unit, Integration, End-to-end, Cross-build. Race runs in CI only (see *Decisions*); locally, run the integration tests with a high `-count`.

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
    - profile format and location, required permissions and the `chmod`/`chown` fixes, and the 1 MiB profile size limit
    - the default view, mount modes, default-path replacement and refused paths
    - the network allowlist, IPv6 entries in brackets (`[::1]:8080`), and that internal addresses are reached only by allowing the address itself (`127.0.0.1:8080`, not `localhost:8080`)
    - how ssh finds host keys (`known_hosts`), and that the home folder is an empty, writable in-memory folder discarded after the run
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
  - rename protection: renames of protected nested paths and their parent folders fail, and under `.: overlay` with a nested entry, writes into the intermediate folders don't reach the host (skipped with the other `overlay` cases on older bubblewrap)
  - hidden `/etc` files
  - an empty, writable, discarded home folder (for example a file written to `~` during the run is gone afterwards and never appears on the host)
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
  - refusals of other hosts, ports and internal addresses, including a `localhost:<port>` entry, which doesn't lift the address filter, while the same server allowed as `127.0.0.1:<port>` works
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
  - pseudo-terminal behaviour and `TIOCSTI` containment, including that the program sees the pseudo-terminal as its controlling terminal and runs in the foreground process group (`__init`'s `TIOCSCTTY` under bubblewrap, see 010's deviation)
  - a background process left running by the program (for example `sleep 60 &` followed by `exit 0`) doesn't outlive the run. `__init` doesn't reap orphans or kill its leftover process group (010's follow-up); the expected guard is bubblewrap's own init in the PID namespace, whose exit ends every process in it. If a process survives, it goes under *Follow-ups*.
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
- **`go.mod` and `go.sum` are written once, by 001.** All three allowed modules are pinned up front, so no later feature edits these shared files. Later features must not run `go mod tidy` or change module versions. If one has to, it records this under *Deviations*. Because nothing imported them yet, 001 left the three `require` lines marked `// indirect`. The Planner checked on 2026-12-05, on 001's branch, that a package importing all three builds and vets without any change to `go.mod` or `go.sum` (`go.sum` already has the full module hashes), and that `go mod tidy` then only removes the `// indirect` comments. That cosmetic cleanup is done once, by 011-hostrun-cli in P4, when all three are imported. On 2026-12-07 the Planner ran `go mod tidy -diff` on `main` (d5d9f99): it removes only the three comments and doesn't touch `go.sum`. 020-profile-ipv6-zone, also in P4, doesn't touch `go.mod`.
- **Go version: `go 1.24.0` floor in `go.mod`, current stable Go for building and CI** (now in `docs/ARCHITECTURE.md`, *Tech stack*). The floor matches Debian 13's Go. So the modules are pinned to the newest versions that still declare `go 1.24.0` (x/sys v0.41.0, x/term v0.40.0, yaml v3.0.6; checked on 2026-12-05), because the latest x/sys and x/term need Go 1.26. CI uses `go-version: stable`, not the floor: the latest `govulncheck` (x/vuln v1.10.0) needs Go 1.26, and it reports standard-library vulnerabilities of the Go it runs with. Locally, developers use go1.27.4. Nothing in CI checks the floor itself; the pinned module versions keep it honest. The floor is raised only under the architecture's *Vulnerability findings* rule (a called vulnerable symbol).
- **`spec` and `profile` don't import each other.** Each declares its own plain data types, and `hostrun` maps profile data to `spec` input. This keeps both dependency lists exactly as in `docs/ARCHITECTURE.md` and lets them be built in parallel.
- **Stub role packages in 001.** `cmd/masen` is written once, and 006, 010 and 011 replace their stubs without touching it.
- **`hostrun` is split** into 011 (CLI, checks, dry-run) and 013 (the real run). 011 puts the run entry point (`runConfig` and the stub `run`) alone in `internal/hostrun/run.go`. 013 replaces that file and adds new files, and doesn't change 011's other files.
- **`--dry-run` prints the `bwrap` command line to stderr**, after the summary, like all other masen output, so the program's stdout stays untouched in every mode. The architecture doesn't name the stream; this is the plan's choice for 011.
- **`hostrun` uses `x/term` for one terminal check.** 011 decides colour with `summary.UseColor`, which needs to know whether stderr is a terminal. `internal/term` doesn't export such a check, so 011 calls `golang.org/x/term.IsTerminal` (a module already required). The architecture's dependency list for `hostrun` doesn't name `x/term`; this was reported to the user as an update for the Architect.
- **End-to-end tests come after the components**, split by topic into separate files (014 to 017). Each relies on the harness from 013 and adds its own helpers in its own file.
- **Ids are numbered by creation, not by priority.** 012-user-docs and 013-hostrun-run are both P5; 018-ci-race and 019-profile-ipv6-brackets, added after the architecture update in 7a2fd96, were P3; 020-profile-ipv6-zone, added from 019's follow-up, is P4 next to 011.
- **How later features read `spec.Mount` (from 002's implementation).** The consumers of `spec.Mount` are 008-bwrap (arguments), 007-summary (display) and 011-hostrun-cli (`rw` paths for its checks). An earlier developer note named "plans 005 and 006" here; that was a numbering mistake, since 005-term and 006-connect don't use `spec`. The fields and conventions they must handle:
  - `/tmp`, `/run`, `/dev` and `/proc` are not in `Spec.Mounts`. 008 emits them before all other mounts; 007 lists them as fixed.
  - The default home is a mount with `Dest == Spec.Home`, origin default and mode `hide`. It stands for a writable empty tmpfs, not a read-only hidden folder: 008 emits `--tmpfs` and never a `--remount-ro` for it, as the architecture now states. An entry at `$HOME` replaces it as usual (`Replaced`).
  - `Symlink` (recreate `/bin` and similar as a symlink), `Generated` (`/etc/ssh/ssh_config`, `Source` is the host file), `Hidden` (built-in `/etc` list), `Socket` and `Replaced`.
  - `SelfBind` (rename protection): `Mode` is the writable parent's mode (`rw` or `overlay`; 002 creates none under `ro` or `hide` parents) and `Source` is the host path below the parent's source. 008 maps mode `rw` to `--bind SOURCE DEST` and mode `overlay` to `--overlay-src SOURCE --tmp-overlay DEST`, never a host `--bind`, as the architecture now states (7a2fd96). Self-binds under an `overlay` parent count as `overlay` use for the version and kernel checks.
  - `HOME` comes from `Input.Env`, and `Input.Masen` must be set.
- **Descriptor numbers in the sandbox.** The control channel's sandbox end is fd 3 (`ExtraFiles[0]` in 013), and 008's data descriptors start at fd 4. 008 exports `bwrap.ControlFD`; 010 can't import `bwrap` (same priority, and the architecture doesn't list that dependency), so it declares its own constant, and 013 tests that the two agree. `__init` marks every inherited descriptor above 3 close-on-exec, so the program gets only 0, 1 and 2.
- **Proxy address-filter exception: strict reading** (confirmed in `docs/ARCHITECTURE.md`, 7a2fd96). 009 lifts the filter only for an IP-literal entry equal to the address; a host-name entry, `localhost` included, never lifts it. The end-to-end tests allow their loopback servers by IP literal, and 012 documents it.
- **Refusal records are declared twice.** `proxy.Refusal` (009) and `summary.Refusal` (007) are separate types, so `summary` doesn't import `proxy` and both can be built in parallel. 013 maps one to the other.
- **GO-2026-5024 in `golang.org/x/sys` v0.41.0 is accepted, not bumped.** `govulncheck` exits 0 on `main` (2026-12-06, and again on 2026-12-07 at d5d9f99 after the P3 merges): masen's code doesn't call the vulnerable symbols, and the finding is reported only for a required module. The fix is in x/sys v0.44.0, which declares `go 1.25.0`, above the `go 1.24.0` floor. Under the architecture's *Vulnerability findings* rule (7a2fd96), a module-only finding is accepted and recorded here; the module is bumped when a fixed version fits the floor or the floor is raised for another reason. 003's follow-up asked to assign the bump to 011; that is declined, and no feature changes module versions. If `govulncheck` ever reports a called symbol (non-zero exit), the Planner adds a fix feature that bumps the module or Go version, even above the floor, and the Architect records the new floor.
- **Race scope in CI only, by 018-ci-race.** `go test -race` fails on the arm64 development machine before any test runs (ThreadSanitizer: unsupported VMA range), so the architecture's Race scope runs only in the CI `check` job (amd64). 004-control and 005-term were verified without it (004's counter race was found with `-count=30`). 018 adds the CI step in P3, alone in touching `.github/workflows/ci.yml` in that priority; 013 edits the same file later, in P5. Developers of concurrent code (009, 010, 013) run their integration tests locally with a high `-count`, and the Race result is checked on the CI run after each merge. A race reported in a closed package becomes a fix feature, not a change inside 018.
- **018's Race step is unverified until the first CI run after the push.** 018 is closed as done for what can be checked locally: the `Race` step is in the `check` job with the exact command, between `Integration` and `Cross-build`, and the workflow parses. Its result has never been seen: the arm64 development machine can't run the race detector, and `main` (d5d9f99) wasn't pushed when P3 was verified. 009 and 010 were verified locally with integration tests at `-count=20` to `-count=100` instead. On the first CI run after the push, the user checks the `Race` step. Any race it reports in `control`, `term`, `connect`, `spec`, `profile`, `proxy`, `sandboxinit` or another merged package becomes a fix feature in the next priority, planned by the Planner from the CI output.
- **The 1 MiB profile size limit** from 003 is now part of `docs/ARCHITECTURE.md` (profile refusals and the Unit scope). 012 documents it.
- **Bare IPv6 allow entries are refused by `profile`, by 019.** 003 accepted `::1` without brackets while 002 refused it. The architecture now requires `profile` and `spec` to apply the same rule, so the error names the profile's path. `profile` is closed, so the change is a new small feature, 019-profile-ipv6-brackets, in P3; 011 depends on it and tests the exit code.
- **IPv6 zones in allow entries are refused, and `profile` changes to match `spec`, by 020.** 019 found that `profile` accepts `[fe80::1%eth0]` while `spec.ParseAllow` refuses it. `spec` is right: the proxy compares and dials canonical addresses, a zone has no meaning for it, and `fe80::/10` is filtered anyway. So `profile` changes, in the small feature 020-profile-ipv6-zone. 011 doesn't depend on it: until 020 is merged, such an entry is still refused, by `spec`, only without the profile's path.

## Closed features
- 001-project-skeleton: done (merged in c18696d)
- 002-spec: done (merged in b05836d)
- 003-profile: done (merged in 05d665f)
- 004-control: done (merged in f84aebd; refused-counter race fixed in dd93b86, merged in fe86a64)
- 005-term: done (merged in 3777940)
- 006-connect: done (merged in c2348a0)
- 007-summary: done (merged in 10677fa)
- 008-bwrap: done (merged in be1f178)
- 009-proxy: done (merged in 764746b)
- 010-sandboxinit: done (merged in bce6c36)
- 018-ci-race: done (merged in d5d9f99; the Race step's result is unverified until the first CI run after the push, see *Decisions*)
- 019-profile-ipv6-brackets: done (merged in 9d526df; zone follow-up in 020-profile-ipv6-zone)
