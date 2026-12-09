# Plan

## Open features

### P5

#### 013-hostrun-run
- **Status:** in progress
- **Depends on:** 011-hostrun-cli, 004-control, 005-term, 006-connect, 009-proxy, 010-sandboxinit
- **Touches:** internal/hostrun/run.go (replaces 011's stub), internal/hostrun/run_*_test.go (new files), internal/hostrun/hostrun_test.go (only to remove `TestRealRunStub`), internal/connect/relay_integration_test.go and internal/sandboxinit/controlfd_test.go (new, test only), internal/bwrap/bwrap.go (package comment only), e2e/harness_test.go, e2e/smoke_test.go, .github/workflows/ci.yml
- **Goal:** Run the sandbox for real: control socketpair, proxy, pseudo-terminal, `bwrap` in its own process group, signal forwarding, setup-failure detection, exit codes, and the refused-request list. Also set up the end-to-end harness and the CI `e2e` job.
- **Acceptance criteria:**
  - Implements the run entry point from 011 by replacing `internal/hostrun/run.go` (`runConfig` and `run`). It doesn't change 011's other files, except removing `TestRealRunStub` from `hostrun_test.go` (it tests the stub's "not implemented" behaviour); its descriptor-closing check moves to 013's own tests. It starts `bwrap` with the extra descriptors and `Setpgid`, and forwards `SIGINT`, `SIGTERM`, `SIGHUP` and `SIGQUIT` over the control channel.
  - Descriptors, as in *Descriptors in the sandbox* under `internal/bwrap` in `docs/ARCHITECTURE.md`: the sandbox end from `control.Pair` is `ExtraFiles[0]` (fd 3, `bwrap.ControlFD`; `ExtraFiles` clears its close-on-exec flag), followed by the data descriptors from `bwrap.Args(s, cwd, program)` in order as `ExtraFiles[1:]` (file `i` is fd `4+i`). The parent closes its copies of all of them once `bwrap` has started, and on every error path before that.
  - `sandboxinit` declares its own fd 3 (`controlFD`, unexported). A test in `internal/sandboxinit/controlfd_test.go` (package `sandboxinit`, importing `internal/bwrap` in the test only) checks that `controlFD == bwrap.ControlFD`. The architecture places this check "in `hostrun`"; it can't live there without exporting `controlFD` from a closed package, so it lives in `sandboxinit`'s test files (see *Decisions*).
  - The stale sentence in the `bwrap` package comment ("The architecture writes Args(spec). Here Args also takes ...") is removed or reworded, since the architecture now names `Args(s spec.Spec, cwd string, program []string)`. No code in `internal/bwrap/` changes.
  - The host side of the control channel is `control.NewListener` on the host end (it takes ownership of it); `proxy.Serve` runs on the `*control.Listener` (`proxy` doesn't import `control`); `Started()` decides between setup failure and the program's exit code. Following the architecture's ordering contract (`control`) and its *Asynchronous state: wait, don't sample* rule (*Testing scopes*), `Started()` is read only after `bwrap` has exited and the listener's `Done()` has closed, with a time limit on the wait for `Done()`; it is never sampled right after `Wait` returns.
  - After `bwrap` exits, `run` calls the proxy's `Close()` (which also closes open `CONNECT` tunnels; `Serve` then returns `http.ErrServerClosed`, which is not an error) and reads the proxy's `Refused()` only after that. It reads `Listener.Refused()` only after `Done()` (or the time limit) and the listener's `Close()`.
  - `term.Relay.Restore` is called on every exit path, including fatal signals and a deferred recover (005 leaves the signal handling to the caller).
  - The refusal list passed to 007's `PrintRefusals` maps each `proxy.Refusal` to a `summary.Refusal` field by field and passes the proxy's `others` count. The colour flag is the one 011 computed with `summary.UseColor` (011 already imports `x/term` for the terminal check; 013 adds no new import of a third-party module).
  - The control listener's refused count (`Listener.Refused()`: invalid descriptors and connections over the `MaxConns` cap of 256) is added to the list. **How is left to the 013 Developer:** either as its own entry (for example method `-`, reason "connection from the sandbox refused (invalid descriptor or over 256 open connections)", `Count` = the count, only when non-zero) or added to `others`. Either satisfies the architecture. The Developer records the choice and the reason in `DONE.md`, and the unit test of `toSummary` covers it; 012 documents what is on `main`.
  - Resolver, dial and upstream failures answer `502` in 009 and are not refusals (architecture *Key decisions*), so they don't appear in the list. 013 doesn't add them.
  - If `bwrap` exits before `started`, the exit code is 125 and `bwrap`'s error output is shown. Otherwise masen exits with `bwrap`'s exit code, which is the exit code from `__init` (128+N if `bwrap` itself was killed by signal N).
  - The terminal is restored on every exit path, and the refused requests are printed after the run.
  - Integration test in `internal/connect/relay_integration_test.go` (package `connect`, so it can call the unexported `run` with the relay's address; `Main` is fixed to `127.0.0.1:3128`): `sandboxinit.Relay` (010) and `__connect` (006) against the real proxy (009) over a control socketpair, without bubblewrap. It covers a `CONNECT` through the relay to an allowed loopback server (allowed by IP literal), a refused request (`403`, recorded in `Refused()`), and the proxy's `Close()` ending an open tunnel.
  - Integration test of `run` itself with a fake `bwrap` (the test binary re-executed, see *Plan*), without bubblewrap: setup failure (exit before `started`) gives 125, exit codes pass through after `started`, data descriptors arrive at fd 4 and up in order, a forwarded signal reaches the fake, and refusals are printed after the run.
  - `e2e/harness_test.go`:
    - builds the binary into a temporary folder outside every test project
    - provides a temporary `HOME` and profile folder with correct permissions, and helpers to run masen and to compare host folder listings before and after
    - fails with a clear message if `bwrap` or unprivileged user namespaces are missing
    - provides a skip helper for `overlay` when bubblewrap is older than 0.11.0. The skip happens in CI (Ubuntu's older bubblewrap) only. The development machine has bubblewrap 0.12.0, so `overlay` tests run and must pass locally, and `DONE.md` records the local result.
  - `e2e/smoke_test.go`: a sandboxed `true` and `false` exit 0 and 1, a missing program exits 127, and a forced `bwrap` setup failure exits 125. One run of `true` with a pseudo-terminal on stdin, stdout and stderr (opened by the test) exits 0, not 125: `__init` exits 125 when `TIOCSCTTY` fails and the terminal isn't already its controlling terminal (010's deviation), which would break every terminal session under bubblewrap. If it fails, the test stays (failing), and the Developer records the error output under *Follow-ups* instead of changing `internal/sandboxinit/` outside its test file, so the Planner plans a fix.
  - `.github/workflows/ci.yml` gains the `e2e` job (apt `bubblewrap curl git openssh-client`, the AppArmor sysctl, the End-to-end command), using the same `actions/checkout` and `actions/setup-go` versions as the `check` job. Updating those versions is 021's job, not 013's.
  - No change to `go.mod` or `go.sum`.
- **Tests:** Lint, Vulnerabilities, Unit, Integration, End-to-end, Cross-build. Race runs in CI only (see *Decisions*); locally, run `go test -tags integration -count=20 ./...` as the architecture's *wait, don't sample* rule asks.
- **Plan:**
  1. Structure for testing. `run(cfg runConfig) int` calls `runWith(cfg, runEnv{...})` with the real values. `runEnv` holds `stdin`, `stdout`, `stderr *os.File`, `resolver proxy.Resolver` (`net.DefaultResolver`), and `notify func(chan<- os.Signal, ...os.Signal)` plus `stopNotify func(chan<- os.Signal)` (`signal.Notify` and `signal.Stop`), so tests can inject signals without signalling the test process. `runConfig` keeps 011's fields (`Bwrap`, `Argv`, `Files`, `Spec`, `Color`), because `hostrun.go` builds it by field name and 013 doesn't change that file. All masen output from `run` goes to `env.stderr`.
  2. `runWith`, in this order. Every step that fails prints one line `masen: <error>` and returns 125, after closing everything opened so far, including `cfg.Files`:
     1. `host, sbx, err := control.Pair()`.
     2. `relay, err := term.Start(env.stdin, env.stdout, env.stderr)`. Right after: `defer relay.Restore()` and a deferred `recover` that calls `relay.Restore()` and re-panics.
     3. `l, err := control.NewListener(host)` (from here on, `l` owns `host`).
     4. `p := proxy.New(cfg.Spec.Allow, env.resolver)`; `go func() { serveErr <- p.Serve(l) }()`.
     5. `notify(sigs, SIGINT, SIGTERM, SIGHUP, SIGQUIT)`, before starting `bwrap`, so a signal can't kill masen between the start and the forwarding. `defer stopNotify(sigs)`.
     6. `cmd := exec.Cmd{Path: cfg.Bwrap, Args: append([]string{"bwrap"}, cfg.Argv...), Stdin/Stdout/Stderr: relay.Stdin()/Stdout()/Stderr(), ExtraFiles: append([]*os.File{sbx}, cfg.Files...), SysProcAttr: &syscall.SysProcAttr{Setpgid: true}}`; `cmd.Start()`. Then close `sbx` and every file in `cfg.Files`, whether or not the start succeeded.
     7. A goroutine forwards each signal from `sigs` with `l.SendSignal`, until the run ends. A send error is ignored (the sandbox may be gone).
     8. `cmd.Wait()`. Then wait for `l.Done()`, at most 2 seconds; after that, `started` is whether `l.Started()` is closed (non-blocking check, now safe, because the listener closes `Started()` in its read loop before that loop ends and closes `Done()`). bubblewrap's own error output reaches the user unchanged, because its stderr is the sandbox's stderr (the pseudo-terminal or the host's stderr); masen doesn't capture it.
     9. `relay.Stop()` (flushes the program's output, discards late terminal replies, restores the terminal).
     10. `p.Close()`; wait for the `Serve` goroutine and treat `http.ErrServerClosed` as success; `l.Close()`.
     11. Build the refusal list with `toSummary(p.Refused(), l.Refused())` (see step 3) and `summary.PrintRefusals(env.stderr, list, others, cfg.Color)`.
     12. Exit code: not `started` prints `masen: the sandbox setup failed (bubblewrap exited with <status> before the program started)` and returns 125. Otherwise `bwrap`'s exit status: the code if it exited, 128+N if it was killed by signal N.
  3. Pure helpers in `run.go`, with unit tests in `run_test.go`: `exitCode(state *os.ProcessState, started bool) int` and `toSummary(list []proxy.Refusal, others, refusedConns int) ([]summary.Refusal, int)` (field-by-field mapping; the listener's count as its own entry or in `others`, as the Developer decides and records in `DONE.md`; zero adds nothing). Also a unit test that `runWith` with an empty or missing `cfg.Bwrap` returns 125 and closes `cfg.Files` (the check `TestRealRunStub` made), with `stdin`, `stdout` and `stderr` set to pipes or files, never the developer's terminal.
  4. `run_integration_test.go` (tag `integration`): a fake `bwrap`. `TestMain` checks an environment variable (for example `MASEN_FAKE_BWRAP=<mode>`); when set, the test binary acts as `bwrap`: it opens fd 3 with `control.NewSandboxFD`, then, depending on the mode, exits 1 without `started`, or sends `started` and exits with a given code, or reads fd 4 and up and prints their contents, or waits for a signal with `RecvSignal` and exits 128+N, or sends a connection through `SendConn` and makes a refused proxy request. `cfg.Bwrap` is `os.Args[0]` and the mode is passed in `cfg.Argv` or the environment. Cover: 125 on setup failure with the fake's stderr shown, exit codes 0, 1 and 42 after `started`, the data descriptor order, signal forwarding through an injected `notify`, and a refusal printed after the run. Run with `-count=20` or more.
  5. `internal/connect/relay_integration_test.go` (tag `integration`, package `connect`; importing `control`, `proxy`, `sandboxinit` and `spec` in the test only): `control.Pair`, `control.NewListener` and `proxy.New` on the host end; `control.NewSandbox` and `sandboxinit.Relay` on a loopback listener on a free port on the other end; `connect`'s unexported `run(args, stdin, stdout, stderr, relayAddr)` as the client. Cover the allowed `CONNECT` to a loopback test server allowed by IP literal, a `403` refusal recorded in `Refused()`, and `Close()` ending an open tunnel. Follow *Asynchronous state: wait, don't sample* in `docs/ARCHITECTURE.md` (*Testing scopes*) here and in step 4.
  6. `internal/sandboxinit/controlfd_test.go`: `if controlFD != bwrap.ControlFD { t.Fatal(...) }`. Also drop or reword the stale "The architecture writes Args(spec)" sentence in the package comment of `internal/bwrap/bwrap.go`; nothing else in that file changes.
  7. Remove `TestRealRunStub` from `internal/hostrun/hostrun_test.go`. Nothing else in that file changes.
  8. `e2e/harness_test.go` (tag `e2e`, package `e2e`): `TestMain` builds `./cmd/masen` with `CGO_ENABLED=0 -trimpath` into `os.MkdirTemp` and checks `bwrap` on `PATH` and a trivial `bwrap --unshare-all --ro-bind / / true` (a clear failure message naming the AppArmor sysctl when it fails). Helpers: `newEnv(t)` (temporary `HOME` with `~/.config/masen` at 0700, a project folder below `HOME`), `writeProfile`, `run(t, env, args...) result` (exit code, stdout, stderr, with a timeout), `listing(dir)` and a before/after comparison, `needOverlay(t)` (parses `bwrap --version`, skips below 0.11.0 with a message), and `withPTY(t, ...)` opening a pseudo-terminal with `x/sys/unix` for stdin, stdout and stderr.
  9. `e2e/smoke_test.go`: `true` (0), `false` (1), a missing program (127), a forced setup failure (125; for example a `bwrap` wrapper script earlier on `PATH`, outside the project and every `rw` mount, that runs the real `bwrap` with an extra invalid option so bubblewrap itself fails, with its error output on stderr; record what was used), and `true` under a pseudo-terminal (0). Each run also checks that the project folder listing is unchanged.
  10. `.github/workflows/ci.yml`: add the `e2e` job as in *Integrations* in `docs/ARCHITECTURE.md`, with the same `uses:` versions as `check`.
  11. Run Lint, Vulnerabilities, Unit, Integration (and `go test -tags integration -count=20 ./...`), End-to-end and Cross-build locally, and record the local `overlay` result (none in the smoke tests is expected) in `DONE.md`.

### P6

#### 022-sandboxinit-controlling-terminal
- **Status:** to do
- **Depends on:** 013-hostrun-run
- **Touches:** internal/sandboxinit/ (code and tests). internal/bwrap/ only if the fix needs an argument change that `docs/ARCHITECTURE.md` already allows (see the criteria); no other P6 feature touches either folder.
- **Goal:** Make terminal sessions work under real bubblewrap. 013's end-to-end test `TestTrueUnderPTY` (`e2e/smoke_test.go`) fails: `masen true` with a pseudo-terminal on stdin, stdout and stderr exits 125 with `masen: init: controlling terminal: operation not permitted` and "sandbox setup failed (bubblewrap exited with status 125 ...)". Suspected cause, not verified: `__init` isn't a session leader under `bwrap --new-session`, so `TIOCSCTTY` returns `EPERM`, and 010's exception (accept the failure only when the terminal already is the controlling terminal) doesn't cover it.
- **Acceptance criteria:**
  - The Developer reproduces the failure with real bubblewrap (0.12.0 on the development machine) before changing code, finds the actual cause, and records it in `DONE.md` with the evidence (for example `__init`'s pid, process group, session id and controlling terminal under bubblewrap, and the `TIOCSCTTY` error). The suspected cause above is a hypothesis.
  - With a pseudo-terminal on 0, 1 and 2, the program sees it as its controlling terminal and runs in its own process group as the terminal's foreground group, as *`internal/sandboxinit`* in `docs/ARCHITECTURE.md` requires. Without a terminal, nothing changes.
  - The security properties stay. `--new-session` exists to stop terminal injection with `TIOCSTI` (*Key decisions*, pseudo-terminal relay with `--new-session` underneath). If the only working fix drops or changes `--new-session` or another fixed `bwrap` option, or otherwise contradicts `docs/ARCHITECTURE.md`, the Developer doesn't make that change: they write a failure report in `DONE.md` naming the architecture text concerned, so the user runs the Architect. A fix that stays within the architecture but shows one of its explanations is wrong (for example "bubblewrap's `--new-session` already gave it a new session") is recorded under *Deviations*, so the Planner can report it to the Architect.
  - A real setup failure still fails: if `__init` gets a terminal and can't make it the controlling terminal (of itself or of the program, depending on the fix), it exits 125 without sending `started`. Any change to 010's exception is recorded in `DONE.md` with the reason.
  - `TestTrueUnderPTY` passes locally without changes to `e2e/`, and so does the whole End-to-end scope. The CI `e2e` job goes green on the first push after the merge; the Developer can't see that run before the merge, so `DONE.md` says the user checks it, like 018's Race step.
  - New integration tests in `internal/sandboxinit` (tag `integration`) reproduce the condition under bubblewrap without bubblewrap: `__init` started the way bubblewrap starts it (as found in the first criterion, for example in a new session without a controlling terminal, or not a session leader) with a pseudo-terminal on 0, 1 and 2, and a program that checks it has the terminal as its controlling terminal (`test -t 0`, opening `/dev/tty`) and is in the foreground process group. The existing `TestControllingTerminal`, which starts `__init` with the terminal already its controlling terminal, still passes. New helpers have unit tests. The tests follow *Asynchronous state: wait, don't sample* (*Testing scopes*).
  - `DONE.md` describes the resulting session and process-group layout under bubblewrap (which process leads the session, which group is in the foreground), so 016's terminal and `TIOCSTI` checks can be planned against it.
  - No change to `go.mod`, `go.sum`, `e2e/` or `internal/hostrun/`.
- **Tests:** Lint, Unit, Integration (locally also with `-count=20`), End-to-end, Cross-build. Race runs in CI only.

### P7

#### 014-e2e-filesystem
- **Status:** to do
- **Depends on:** 013-hostrun-run, 022-sandboxinit-controlling-terminal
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
- **Depends on:** 013-hostrun-run, 022-sandboxinit-controlling-terminal
- **Touches:** e2e/network_test.go
- **Goal:** End-to-end coverage of network isolation and the proxy.
- **Acceptance criteria:** End-to-end tests, offline, against loopback test servers that the test profiles allow explicitly, cover:
  - allowlisted HTTP and HTTPS through the proxy with curl and git
  - the ssh `ProxyCommand` route (`ssh -G` and a tunnel to a local test server)
  - refusals of other hosts, ports and internal addresses, including a `localhost:<port>` entry, which doesn't lift the address filter, while the same server allowed as `127.0.0.1:<port>` works, each listed after the run
  - an allowed request that fails upstream (for example an allowed IP literal and port with no server listening) gets `502` and does not appear in the refused-request list
  - no DNS and no direct connections
  - host abstract Unix sockets being unreachable

  The same rule as in 014 applies to component bugs.
- **Tests:** Lint, End-to-end.

#### 017-e2e-refusals
- **Status:** to do
- **Depends on:** 013-hostrun-run, 022-sandboxinit-controlling-terminal
- **Touches:** e2e/refusals_test.go
- **Goal:** End-to-end coverage of profile and current-folder refusals.
- **Acceptance criteria:**
  - End-to-end tests cover profile refusals (symlink, hardlink, ownership, permissions, the profile folder inside the current folder or an `rw` mount) and unsafe current folders, all exiting 125 with the path and the fix named.
  - If a case such as a foreign owner can't be set up without privileges, the test skips with a message, and the gap is recorded under *Deviations*.
  - The same rule as in 014 applies to component bugs.
- **Tests:** Lint, End-to-end.

#### 021-ci-actions-node24
- **Status:** to do
- **Depends on:** 013-hostrun-run, 022-sandboxinit-controlling-terminal
- **Touches:** .github/workflows/ci.yml
- **Goal:** Move the CI workflow off the deprecated Node.js 20 runtime: GitHub Actions warns that `actions/checkout@v4` and `actions/setup-go@v5` run on Node.js 20.
- **Acceptance criteria:**
  - Every `uses:` in both jobs (`check` and 013's `e2e`) names a major version of `actions/checkout` and `actions/setup-go` that runs on Node.js 24. The Developer checks the versions in the actions' release notes and records them in `DONE.md` (expected: `actions/checkout@v5` or newer, `actions/setup-go@v6` or newer).
  - `go-version: stable` and every step's command stay unchanged.
  - The first CI run after the merge passes and shows no Node.js 20 deprecation warning. The Developer can't see that run before the merge, so `DONE.md` says it is to be checked by the user, like 018's Race step.
- **Tests:** Lint (the workflow itself is checked by the CI run after the push).

#### 012-user-docs
- **Status:** to do
- **Depends on:** 013-hostrun-run, 022-sandboxinit-controlling-terminal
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
    - the refused-request list after the run: what it shows (at most 100 entries plus a count of the rest, including connections the control channel refused, as 013 implemented it), and that an allowed request that fails upstream (name not resolved, connection failed) gets `502` and is not listed
    - how ssh finds host keys (`known_hosts`), and that the home folder is an empty, writable in-memory folder discarded after the run
    - the threat model and known limitations, including terminal escape sequences and the advice to disable OSC 52
  - Statements match the implemented behaviour on `main` at the time of writing.
- **Tests:** Lint (no code change expected).

#### 016-e2e-process-terminal
- **Status:** to do
- **Depends on:** 013-hostrun-run, 022-sandboxinit-controlling-terminal
- **Touches:** e2e/process_test.go
- **Goal:** End-to-end coverage of environment, exit codes, signals, the terminal and `--dry-run`.
- **Acceptance criteria:** End-to-end tests cover:
  - the environment being empty apart from the safe list and the profile's names
  - exit codes, including 128+N, and signal forwarding
  - pseudo-terminal behaviour and `TIOCSTI` containment, including that the program sees the pseudo-terminal as its controlling terminal and runs in the foreground process group, checked against the session and process-group layout under bubblewrap that 022 records in its `DONE.md`
  - a background process left running by the program (for example `sleep 60 &` followed by `exit 0`) doesn't outlive the run. `__init` doesn't reap orphans or kill its leftover process group (010's follow-up); the expected guard is bubblewrap's own init in the PID namespace, whose exit ends every process in it. If a process survives, it goes under *Follow-ups*.
  - `--dry-run`, including refusals during a dry run

  The same rule as in 014 applies to component bugs.
- **Tests:** Lint, End-to-end.

## Decisions
- **`go.mod` and `go.sum` are written once, by 001.** All three allowed modules are pinned up front, so no later feature edits these shared files. Later features must not run `go mod tidy` or change module versions. If one has to, it records this under *Deviations*. Because nothing imported them yet, 001 left the three `require` lines marked `// indirect`. The Planner checked on 2026-12-05, on 001's branch, that a package importing all three builds and vets without any change to `go.mod` or `go.sum` (`go.sum` already has the full module hashes), and that `go mod tidy` then only removes the `// indirect` comments. That cosmetic cleanup was done once, by 011-hostrun-cli: verified on `main` (0981c49), its `go.mod` change removes only the three comments, with no version, `go` line or `go.sum` change (011's `DONE.md` calls it "golang.org/x/term added", which is inaccurate: the module was already required). No later feature changes `go.mod` or `go.sum`.
- **Go version: `go 1.24.0` floor in `go.mod`, current stable Go for building and CI** (now in `docs/ARCHITECTURE.md`, *Tech stack*). The floor matches Debian 13's Go. So the modules are pinned to the newest versions that still declare `go 1.24.0` (x/sys v0.41.0, x/term v0.40.0, yaml v3.0.6; checked on 2026-12-05), because the latest x/sys and x/term need Go 1.26. CI uses `go-version: stable`, not the floor: the latest `govulncheck` (x/vuln v1.10.0) needs Go 1.26, and it reports standard-library vulnerabilities of the Go it runs with. Locally, developers use go1.27.4. Nothing in CI checks the floor itself; the pinned module versions keep it honest. The floor is raised only under the architecture's *Vulnerability findings* rule (a called vulnerable symbol).
- **`spec` and `profile` don't import each other.** Each declares its own plain data types, and `hostrun` maps profile data to `spec` input. This lets them be built in parallel. Now part of the architecture's *Key decisions* ("Packages are connected only through `hostrun`", 40958e4).
- **Stub role packages in 001.** `cmd/masen` is written once, and 006, 010 and 011 replace their stubs without touching it.
- **`hostrun` is split** into 011 (CLI, checks, dry-run) and 013 (the real run). 011 put the run entry point (`runConfig` and the stub `run`, which returns 125 with "not implemented") alone in `internal/hostrun/run.go`. 013 replaces that file and adds new files. Its only change to 011's other files is removing `TestRealRunStub` from `hostrun_test.go`, which tests the stub's behaviour; 013 keeps its descriptor check in its own tests.
- **`--dry-run` prints the `bwrap` command line to stderr**, after the summary, like all other masen output, so the program's stdout stays untouched in every mode. The architecture doesn't name the stream; this is the plan's choice for 011.
- **`hostrun` uses `x/term` for one terminal check.** 011 decides colour with `summary.UseColor`, which needs to know whether stderr is a terminal. `internal/term` doesn't export such a check, so 011 calls `golang.org/x/term.IsTerminal` (a module already required). The architecture now lists `x/term` among `hostrun`'s dependencies, with the colour check (40958e4); 011's follow-up is resolved.
- **End-to-end tests come after the components**, split by topic into separate files (014 to 017). Each relies on the harness from 013 and adds its own helpers in its own file.
- **Ids are numbered by creation, not by priority.** 018-ci-race and 019-profile-ipv6-brackets, added after the architecture update in 7a2fd96, were P3; 020-profile-ipv6-zone, added from 019's follow-up, was P4 next to 011; 021-ci-actions-node24 is P7 next to the end-to-end features; 022-sandboxinit-controlling-terminal, added from 013's end-to-end finding, is P6, alone, and moved every other open feature to P7.
- **How later features read `spec.Mount` (from 002's implementation).** The consumers of `spec.Mount` are 008-bwrap (arguments), 007-summary (display) and 011-hostrun-cli (`rw` paths for its checks). An earlier developer note named "plans 005 and 006" here; that was a numbering mistake, since 005-term and 006-connect don't use `spec`. The fields and conventions they must handle:
  - `/tmp`, `/run`, `/dev` and `/proc` are not in `Spec.Mounts`. 008 emits them before all other mounts; 007 lists them as fixed.
  - The default home is a mount with `Dest == Spec.Home`, origin default and mode `hide`. It stands for a writable empty tmpfs, not a read-only hidden folder: 008 emits `--tmpfs` and never a `--remount-ro` for it, as the architecture now states. An entry at `$HOME` replaces it as usual (`Replaced`).
  - `Symlink` (recreate `/bin` and similar as a symlink), `Generated` (`/etc/ssh/ssh_config`, `Source` is the host file), `Hidden` (built-in `/etc` list), `Socket` and `Replaced`.
  - `SelfBind` (rename protection): `Mode` is the writable parent's mode (`rw` or `overlay`; 002 creates none under `ro` or `hide` parents) and `Source` is the host path below the parent's source. 008 maps mode `rw` to `--bind SOURCE DEST` and mode `overlay` to `--overlay-src SOURCE --tmp-overlay DEST`, never a host `--bind`, as the architecture now states (7a2fd96). Self-binds under an `overlay` parent count as `overlay` use for the version and kernel checks.
  - `HOME` comes from `Input.Env`, and `Input.Masen` must be set.
- **Descriptor numbers in the sandbox** are now in the architecture (`internal/bwrap`, *Descriptors in the sandbox*, 40958e4): fd 3 control, fd `4+i` data. 008 exports `bwrap.ControlFD`; `sandboxinit` declares its own unexported `controlFD`, because it doesn't import `bwrap`. The architecture says "a test in `hostrun` checks that the two agree". A `hostrun` test can't see the unexported `controlFD`, and exporting it would change a closed package for a test, so 013 puts the check in `internal/sandboxinit/controlfd_test.go` (package `sandboxinit`, importing `bwrap` in the test only), which meets the intent. Reported to the user as a wording fix for the Architect.
- **Proxy address-filter exception: strict reading** (confirmed in `docs/ARCHITECTURE.md`, 7a2fd96). 009 lifts the filter only for an IP-literal entry equal to the address; a host-name entry, `localhost` included, never lifts it. The end-to-end tests allow their loopback servers by IP literal, and 012 documents it.
- **Refusal records are declared twice.** `proxy.Refusal` (009) and `summary.Refusal` (007) are separate types, so `summary` doesn't import `proxy` and both can be built in parallel. 013 maps one to the other. Now part of the architecture's *Key decisions* (40958e4), together with `proxy` taking any `net.Listener` instead of importing `control`.
- **`bwrap`'s stale package comment is fixed by 013.** The comment in `internal/bwrap/bwrap.go` says "The architecture writes Args(spec)", which 40958e4 made untrue. `internal/bwrap` is closed (008), and a feature of its own for one comment isn't worth a Developer run, so 013, alone in P5, gets `internal/bwrap/bwrap.go` in *Touches* for the package comment only. 013 is the feature that calls `Args`, so it is the natural reader.
- **GO-2026-5024 in `golang.org/x/sys` v0.41.0 is accepted, not bumped.** `govulncheck` exits 0 on `main` (2026-12-06, and again on 2026-12-07 at d5d9f99 after the P3 merges): masen's code doesn't call the vulnerable symbols, and the finding is reported only for a required module. The fix is in x/sys v0.44.0, which declares `go 1.25.0`, above the `go 1.24.0` floor. Under the architecture's *Vulnerability findings* rule (7a2fd96), a module-only finding is accepted and recorded here; the module is bumped when a fixed version fits the floor or the floor is raised for another reason. 003's follow-up asked to assign the bump to 011; that is declined, and no feature changes module versions. If `govulncheck` ever reports a called symbol (non-zero exit), the Planner adds a fix feature that bumps the module or Go version, even above the floor, and the Architect records the new floor.
- **Race scope in CI only, by 018-ci-race.** `go test -race` fails on the arm64 development machine before any test runs (ThreadSanitizer: unsupported VMA range), so the architecture's Race scope runs only in the CI `check` job (amd64). 004-control and 005-term were verified without it (004's counter race was found with `-count=30`). 018 adds the CI step in P3, alone in touching `.github/workflows/ci.yml` in that priority; 013 edits the same file later, in P5. Developers of concurrent code (009, 010, 013) run their integration tests locally with a high `-count`, and the Race result is checked on the CI run after each merge. A race reported in a closed package becomes a fix feature, not a change inside 018.
- **018's Race step is verified green on GitHub.** The first real run, on 4965644 (all P1 to P3 features), passed every step including `Race` (GitHub Actions run 47786826465). The P4 merges (dbc6fc8, efd72aa) and the test fix 0981c49 aren't pushed yet, so `Race` hasn't run on `hostrun` or the changed `sandboxinit` test. After the next push, the user checks the `Race` step again. Any race it reports becomes a fix feature in the next priority, planned by the Planner from the CI output.
- **The 1 MiB profile size limit** from 003 is now part of `docs/ARCHITECTURE.md` (profile refusals and the Unit scope). 012 documents it.
- **Bare IPv6 allow entries are refused by `profile`, by 019.** 003 accepted `::1` without brackets while 002 refused it. The architecture now requires `profile` and `spec` to apply the same rule, so the error names the profile's path. `profile` is closed, so the change is a new small feature, 019-profile-ipv6-brackets, in P3; 011 depends on it and tests the exit code.
- **IPv6 zones in allow entries are refused, and `profile` changes to match `spec`, by 020.** 019 found that `profile` accepts `[fe80::1%eth0]` while `spec.ParseAllow` refuses it. `spec` is right: the proxy compares and dials canonical addresses, a zone has no meaning for it, and `fe80::/10` is filtered anyway. So `profile` changes, in the small feature 020-profile-ipv6-zone. 011 doesn't depend on it: until 020 is merged, such an entry is still refused, by `spec`, only without the profile's path.

- **012-user-docs moves to P6, after 013.** The README must match the behaviour on `main`, and the run itself (exit codes, the pseudo-terminal, signals, the refused-request list) exists only once 013 is merged. 012 now depends on 013 instead of 011. P5 has only 013, because every other open feature depends on it. It later moved to P7, after 022, with the other features that follow 013 (see the 022 decision below).
- **Node.js 20 deprecation in CI is a separate chore, 021, in P7.** GitHub Actions warns that `actions/checkout@v4` and `actions/setup-go@v5` run on the deprecated Node.js 20. The fix touches only `.github/workflows/ci.yml`, which 013 also edits in P5 (the `e2e` job), so 021 comes after 013 and updates both jobs at once. It keeps depending on 013 for that reason, even though it has nothing to do with the run. It also depends on 022, so its "first CI run after the merge passes" check runs against a green `e2e` job. No other P7 feature touches the workflow.
- **Asynchronous state: wait, don't sample.** The rules are now in `docs/ARCHITECTURE.md` (*Testing scopes*, 40958e4), and `control`'s ordering contract covers `Started()` and `Done()`; Developers follow those, and this plan doesn't repeat them. History: 004's `TestConnectionCap` (fixed in dd93b86) and 010's `TestStartedSentBeforeLookup` (fixed in 0981c49; before, it failed about 1 in 4 full `-count=20` integration runs under parallel load; afterwards 5 such loops passed). 013's `run` applies the rule in production code.
- **The controlling-terminal fix is 022, alone in P6 after 013; the CI `e2e` job is red in between.** 013's `TestTrueUnderPTY` fails under real bubblewrap (`masen: init: controlling terminal: operation not permitted`, exit 125). `internal/sandboxinit` is closed (010), and 013's plan keeps the failing test and leaves the fix to a new feature. So from 013's merge until 022's merge, the CI `e2e` job on `main` is expected red because of that one test; this is not a reason to hold or revert 013. While it lasts, the Planner's verification judges the End-to-end scope with that test as the only expected failure. 022 runs alone in P6 (the user's choice, over running it in parallel with 014, 015, 017 and 021): it turns `main`'s `e2e` job green before the rest starts, so every later end-to-end feature and the CI chore are built and verified against a green End-to-end scope, and a red `e2e` run after their merges points at them. All six remaining features (012, 014, 015, 016, 017, 021) are in P7 and depend on 022 as well as 013; 012 (documents terminal behaviour) and 016 (tests it, against the layout 022 records) need 022's result directly. 022 may change only `internal/sandboxinit/` (and `internal/bwrap/` within what the architecture allows); a fix that weakens `--new-session` goes to the Architect first.
- **Resolver, dial and upstream failures (`502`) are not refusals** (architecture *Key decisions*, 40958e4). 013 doesn't list them, 012 documents it, and 015 tests it end to end.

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
- 010-sandboxinit: done (merged in bce6c36; flaky `TestStartedSentBeforeLookup` fixed on `main` in 0981c49, see *Decisions*; controlling terminal under bubblewrap fixed by 022-sandboxinit-controlling-terminal)
- 011-hostrun-cli: done (merged in dbc6fc8; the `run` stub in `internal/hostrun/run.go` is replaced by 013)
- 018-ci-race: done (merged in d5d9f99; Race step verified green on GitHub in run 47786826465 for 4965644, see *Decisions*)
- 019-profile-ipv6-brackets: done (merged in 9d526df; zone follow-up in 020-profile-ipv6-zone)
- 020-profile-ipv6-zone: done (merged in efd72aa)
