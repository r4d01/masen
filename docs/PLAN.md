# Plan

## Open features

### P7

All P7 features depend only on closed features (013 and 022, both done), so they can all run in parallel. Their *Touches* don't overlap. Common rules for the four end-to-end features (014, 015, 016, 017):
- They don't change `e2e/harness_test.go` or `e2e/smoke_test.go`. They use what the harness offers (`masenBin`, `bwrapBin`, `newEnv`, `writeProfile`, `run`, `runOptsIn` with `runOpts`, `listing`, `sameListing`, `needOverlay`, `withPTY`). Anything more (another working folder, extra host environment variables, starting masen without waiting, writing to a pseudo-terminal, test servers) goes into the feature's own file.
- All files are in the one package `e2e`, so features built in parallel can collide on identifiers even without touching the same file. Every new top-level identifier (functions, types, variables, constants) starts with the feature's prefix: `fs` (014), `net` (015), `proc` (016), `ref` (017). Test function names start with `TestFS`, `TestNet`, `TestProc` and `TestRef`.
- Every run checks with `listing`/`sameListing` that the host folders the test didn't mean to change (the temporary `HOME` and the project folder, at least) are unchanged, unless the test checks a deliberate change.
- They follow *Asynchronous state: wait, don't sample* (*Testing scopes* in `docs/ARCHITECTURE.md`): wait for a positive condition with a deadline, never with a fixed sleep.
- A bug found in a component is fixed in the feature only if the fix is small, and recorded under *Deviations*. Otherwise it goes under *Follow-ups* and the test stays, failing, so the Planner plans a fix.
- `go.mod`, `go.sum` and everything under `internal/` and `cmd/` stay unchanged (except a small component fix as above).

#### 014-e2e-filesystem
- **Status:** to do
- **Depends on:** 013-hostrun-run, 022-sandboxinit-controlling-terminal (both done)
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

  `overlay` cases call `needOverlay(t)` and skip on bubblewrap older than 0.11.0 (CI only). They run and must pass locally on the development machine (bubblewrap 0.12.0); `DONE.md` records the local result, with the number of `overlay` tests run.
- **Tests:** Lint, End-to-end.
- **Plan:**
  1. Each test runs a short `sh -c '...'` inside the sandbox through `run`/`runOptsIn` and checks the exit code, stdout and the host listings. Programs used are in `/usr` on Debian and Ubuntu (`sh`, `ls`, `cat`, `touch`, `mv`, `test`).
  2. Default view: `/usr` and `/etc` exist and refuse writes (`touch` fails); the current folder is writable and the write appears on the host; `$HOME` is empty apart from the project folder's path, writable, and a file written there is gone on the host afterwards (listing of the temporary `HOME` minus the project unchanged); `/tmp` and `/run` are private (a marker file created on the host in `/tmp` isn't visible; a write to `/tmp` inside doesn't reach the host); `/run/masen/masen` exists; `/proc` shows the sandbox's own PID 1; `/var`, `/opt` and `/srv` are absent.
  3. Mount modes, each once from the profile and once from `--mount`, on folders and on files created in a temporary folder outside the project (under the test's `HOME` or a `t.TempDir()`): `ro` (readable, writes fail), `rw` (writes reach the host), `overlay` (writes succeed inside, the host is unchanged; `needOverlay`), `hide` (folder empty and read-only, file empty). Nested overrides, for example `data: rw` with `data/secret: hide` and `data/ro: ro`. A missing path and a duplicate destination (within the profile, and between the profile and `--mount`) exit 125 with the path named.
  4. Rename protection: with `.` `rw` and `a/b/c: ro`, `mv a x` and `mv a/b x` fail inside the sandbox and the host tree is unchanged. With `.: overlay` and `a/b/c: ro`, writing into `a` and `a/b` succeeds inside but nothing reaches the host (`needOverlay`).
  5. Hidden `/etc` files: each entry of the built-in list that exists on the host (`/etc/machine-id` on both machines) reads as empty inside. `/etc/machine-id: ro` shows the real content. Entries missing on the host are skipped with a log line.
  6. Default paths: `$HOME: ro` shows the real (temporary) home read-only; `.: overlay` leaves the host project unchanged after writes (`needOverlay`); `.: ro` refuses writes.
  7. Refused mount paths, from the profile and from `--mount`: `/`, `/proc/self`, `/dev`, `/tmp`, `/run`, `/run/masen`, `/etc/ssh/ssh_config` each exit 125 with the path named, and no sandbox starts (a program that would create a marker file in the project doesn't run). Allowed: `/dev/null` `ro`, a folder created by the test below the host `/tmp` (for example `t.TempDir()`), and a path below `/run` that exists on the host (for example `/run/user/<uid>` if present, else skip with a message).
  8. Symlink check: `.git/hooks` replaced by a symlink to a fake `~/.ssh` with `.git/hooks: ro`, and `secrets` replaced by a symlink to another folder with `secrets/key: hide`, both exit 125 naming the symlink and its target; `~/.gitconfig` as a symlink into a dotfiles folder outside the project mounts and reads fine.
  9. Every test compares host listings before and after (the project, the temporary `HOME`, and the folders the test created), and a dedicated test checks that a run with mounted symlinks creates nothing on the host.
  10. Run Lint and End-to-end locally (bubblewrap 0.12.0, so `overlay` cases run) and record the results.

#### 015-e2e-network
- **Status:** to do
- **Depends on:** 013-hostrun-run, 022-sandboxinit-controlling-terminal (both done)
- **Touches:** e2e/network_test.go
- **Goal:** End-to-end coverage of network isolation and the proxy.
- **Acceptance criteria:** End-to-end tests, offline, against loopback test servers that the test profiles allow explicitly (by IP literal, as `127.0.0.1:<port>`), cover:
  - allowlisted HTTP and HTTPS through the proxy with curl and git
  - the ssh `ProxyCommand` route (`ssh -G` and a tunnel to a local test server)
  - refusals of other hosts, ports and internal addresses, including a `localhost:<port>` entry, which doesn't lift the address filter, while the same server allowed as `127.0.0.1:<port>` works, each listed after the run
  - an allowed request that fails upstream (for example an allowed IP literal and port with no server listening) gets `502` and does not appear in the refused-request list
  - no DNS and no direct connections
  - host abstract Unix sockets being unreachable
- **Tests:** Lint, End-to-end.
- **Plan:**
  1. Pitfall: the sandbox sets `NO_PROXY`/`no_proxy` to `localhost,127.0.0.1,::1`, so curl and git would connect to `127.0.0.1` directly, inside the sandbox's own loopback, and fail. Commands aimed at the host's test servers clear them (for example `env -u NO_PROXY -u no_proxy curl ...`, or `curl --noproxy ''`), and the test says why in a comment.
  2. Test servers in the test process on `127.0.0.1:0`: `httptest.NewServer` (plain HTTP) and `httptest.NewTLSServer` (HTTPS). The TLS certificate is written as PEM to a file outside the project (for example in a `t.TempDir()` below `/tmp`) and mounted `ro` with `--mount`; curl uses `--cacert`, git `-c http.sslCAInfo=...`.
  3. curl: plain HTTP and HTTPS to the allowed servers return the expected body; the server sees `Host` as the checked host and port.
  4. git over HTTPS: a bare repository in a temporary folder outside the project, served with `net/http/cgi` running `$(git --exec-path)/git-http-backend` (`GIT_PROJECT_ROOT`, `GIT_HTTP_EXPORT_ALL=1`) behind the TLS server; `git clone` inside the sandbox into the project folder succeeds and the commit is there.
  5. ssh: if the host has no `/etc/ssh/ssh_config`, skip with a message (the generated file then doesn't exist). `ssh -G 127.0.0.1` inside shows `proxycommand /run/masen/masen __connect %h %p`. Tunnel: a TCP server on `127.0.0.1:<port>` (allowed) that writes an SSH banner such as `SSH-2.0-masen-e2e\r\n`; `ssh -v -o BatchMode=yes -p <port> 127.0.0.1 true` inside fails (no real server), but its debug output shows the remote version `masen-e2e`, which proves the route through `__connect`, the relay and the proxy.
  6. Refusals, each checked as `403` from curl inside and as an entry in the `Refused requests:` list on stderr after the run: a host not on the list (for example `http://example.invalid/`), an allowed host on another port, and an internal address reached by name (`localhost:<port>` allowed, the same server refused), while `127.0.0.1:<port>` reaches it.
  7. Upstream failure: an allowed `127.0.0.1:<port>` with nothing listening (a port taken and closed by the test) gives `502` (curl `-w '%{http_code}'`), and the refused-request list doesn't mention it.
  8. No DNS: `getent hosts example.com` (or curl with `--noproxy '*'` to a name) fails inside. No direct connections: `curl --noproxy '*'` to the host test server's `127.0.0.1:<port>` fails (the sandbox's loopback has no server there), and to a non-loopback address such as `192.0.2.1` fails at once (network unreachable).
  9. Abstract sockets: the test listens on an abstract Unix socket with a unique name (`@masen-e2e-<random>`) serving HTTP; on the host `curl --abstract-unix-socket` reaches it (control), inside the sandbox the same command fails.
  10. Run Lint and End-to-end locally and record the results.

#### 016-e2e-process-terminal
- **Status:** to do
- **Depends on:** 013-hostrun-run, 022-sandboxinit-controlling-terminal (both done)
- **Touches:** e2e/process_test.go, e2e/testdata/ttyprobe/ (new, only if the Developer chooses a Go helper program, see *Plan*)
- **Goal:** End-to-end coverage of environment, exit codes, signals, the terminal and `--dry-run`.
- **Acceptance criteria:** End-to-end tests cover:
  - the environment being empty apart from the safe list, the variables masen sets, and the profile's names
  - exit codes, including 128+N, and signal forwarding
  - pseudo-terminal behaviour and `TIOCSTI` containment, checked against the layout 022 measured under bubblewrap 0.12.0 (`docs/plans/022-sandboxinit-controlling-terminal/DONE.md`): bubblewrap is sandbox PID 1, leads its own session and has no controlling terminal; `masen __init` leads a session of its own (it calls `setsid`) whose controlling terminal is masen's pseudo-terminal; the program has its own process group, is in `__init`'s session (not leading it), and is the terminal's foreground group. Tests check these relations, never fixed PIDs other than 1.
  - a background process left running by the program (for example `sleep 60 &` followed by `exit 0`) doesn't outlive the run. `__init` doesn't reap orphans or kill its leftover process group (010's follow-up); the expected guard is bubblewrap's own init in the PID namespace, whose exit ends every process in it. If a process survives, it goes under *Follow-ups*.
  - `--dry-run`, including refusals during a dry run
- **Tests:** Lint, End-to-end.
- **Plan:**
  1. Own helpers in `process_test.go` (prefix `proc`): a runner that sets extra host environment variables and can start masen without waiting (`cmd.Start`, then `Wait` with the harness's timeout), so the test can signal it. Readiness comes from the program itself (a line on stdout, or a marker file in the project folder), awaited with a deadline.
  2. Environment: run with extra host variables (for example `SECRET_TOKEN`, `GOFLAGS`, `TERM`, `LANG`) and a profile with `env: [GOFLAGS, MISSING_VAR]`; `env` inside prints exactly the safe-list names that are set, the masen-set names (`HOME`, `MASEN`, the four proxy variables, `NO_PROXY`, `no_proxy`, `NODE_USE_ENV_PROXY`) and `GOFLAGS`, with the expected values for the masen-set ones; `SECRET_TOKEN` and `MISSING_VAR` are absent.
  3. Exit codes: `sh -c 'exit 42'` gives 42; `sh -c 'kill -TERM $$'` gives 143 and `kill -KILL` gives 137; a non-executable file in the project gives 126; a missing program 127 (already in 013's smoke test; don't repeat it).
  4. Signal forwarding: start `sh -c 'trap "exit 7" INT; echo ready; while :; do sleep 0.1; done'`, wait for `ready`, send `SIGINT` to masen, expect 7. The same with `SIGTERM` and no trap gives 143. `SIGHUP` and `SIGQUIT` reach the program too (trap and distinct exit codes).
  5. Terminal: with `withPTY` (stdin, stdout and stderr on the test's pseudo-terminal), a program `sh -c '...'` checks and prints: `test -t 0`; `/dev/tty` opens; from `/proc/$$/stat` the shell's pgrp equals its pid, its session differs from its pid, its `tpgid` equals its pgrp and its `tty_nr` is not 0; `/proc/<session>/cmdline` is `masen __init ...`; `/proc/1/stat` has `tty_nr` 0. The test parses the output from the master side. Without a terminal (pipes), `test -t 0` fails and the program still runs.
  6. `TIOCSTI` containment: a small static helper (either `e2e/testdata/ttyprobe/main.go` built with `CGO_ENABLED=0` into a temporary folder below `/tmp` and mounted `ro` with `--mount`, or an equivalent the Developer finds; record the choice) runs under `withPTY` and (a) injects a byte with `TIOCSTI` into fd 0 and reads it back from fd 0 inside the sandbox; if the kernel refuses `TIOCSTI` (`dev.tty.legacy_tiocsti = 0`, error `EIO`), it reports that and the test logs it instead of failing; (b) checks that 0, 1 and 2 all refer to the same terminal as `/dev/tty`; (c) checks that the test's own pseudo-terminal (its `/dev/pts/<n>` number, passed as an argument) can't be opened inside the sandbox. The local value of `dev.tty.legacy_tiocsti` (1 on the development machine) and what CI showed go into `DONE.md`.
  7. Background process: `sh -c 'sleep 61.4321 & exit 0'` exits 0, and afterwards no host process has the command line `sleep 61.4321` (scan `/proc/*/cmdline`, waiting up to a few seconds for it to disappear rather than sampling once).
  8. `--dry-run`: exits 0, prints the warning, the summary and a `bwrap` command line on stderr, leaves stdout empty, and doesn't start the program (a program that would create a marker file doesn't run). A refusal during a dry run (for example `--mount /` or a missing path) exits 125 as in a real run.
  9. Run Lint and End-to-end locally and record the results.

#### 017-e2e-refusals
- **Status:** to do
- **Depends on:** 013-hostrun-run, 022-sandboxinit-controlling-terminal (both done)
- **Touches:** e2e/refusals_test.go
- **Goal:** End-to-end coverage of profile and current-folder refusals.
- **Acceptance criteria:**
  - End-to-end tests cover profile refusals (symlink, hardlink, ownership, permissions, the profile folder inside the current folder or an `rw` mount) and unsafe current folders, all exiting 125 with the path and the fix named.
  - If a case such as a foreign owner can't be set up without privileges, the test skips with a message, and the gap is recorded under *Deviations*.
- **Tests:** Lint, End-to-end.
- **Plan:**
  1. Own helper in `refusals_test.go` (prefix `ref`): a runner like `runOptsIn` that takes the working folder, since the harness always runs in the project folder.
  2. Profile file refusals, with `--profile NAME` and with the default `project-<hash>.yaml`: a symlinked profile, a profile with a second hardlink, mode 0664 and 0646, a profile larger than 1 MiB; each exits 125 and stderr names the path and the fix (`chmod go-w ...`, "remove the extra hardlink", "replace the symlink with a regular file"). Mode 0600 and 0755 are accepted (exit 0).
  3. Folder refusals: `~/.config/masen`, `~/.config` and `$HOME` each with a group or world write bit exit 125 naming the folder.
  4. Ownership: a profile or folder owned by another user can't be created without privileges; the test skips with a message (record the gap under *Deviations*), unless the Developer finds an unprivileged way.
  5. Profile folder overlap: `--mount ~/.config:rw` and `--mount ~/.config/masen:rw` exit 125 with the "mount ... ro or overlay instead of rw" fix; the same with `ro` works. Running from a folder that contains the profile folder without being `$HOME` or an ancestor of it (for example from `~/.config`) exits 125 with the overlap refusal, both when `~/.config/masen` exists and when it doesn't.
  6. Unsafe current folders: running from `$HOME`, from an ancestor of `$HOME`, from `/`, `/usr`, `/etc`, `/tmp` and `/run` exits 125 naming the folder; nothing starts and no host listing changes.
  7. Run Lint and End-to-end locally and record the results.

#### 021-ci-actions-node24
- **Status:** to do
- **Depends on:** 013-hostrun-run, 022-sandboxinit-controlling-terminal (both done)
- **Touches:** .github/workflows/ci.yml
- **Goal:** Move the CI workflow off the deprecated Node.js 20 runtime. GitHub Actions run 48299472932 (on 1b70d07) still warns, in both jobs, that `actions/checkout@v4` and `actions/setup-go@v5` target Node.js 20.
- **Acceptance criteria:**
  - Every `uses:` in both jobs (`check` and `e2e`, four lines in total) names a major version of `actions/checkout` and `actions/setup-go` that runs on Node.js 24. The Developer checks the versions in the actions' release notes and records them in `DONE.md` (expected: `actions/checkout@v5` or newer, `actions/setup-go@v6` or newer).
  - `go-version: stable` and every step's name and command stay unchanged.
  - The first CI run after the merge passes in both jobs and shows no Node.js 20 deprecation annotation. The Developer can't see that run before the merge, so `DONE.md` says it is to be checked by the user.
- **Tests:** Lint (the workflow itself is checked by the CI run after the push).
- **Plan:**
  1. Look up the current major versions of `actions/checkout` and `actions/setup-go` and their Node.js runtime (`runs.using` in each action's `action.yml` at that tag), and note any breaking changes that affect this workflow (for example `setup-go` caching defaults).
  2. Replace the four `uses:` lines; change nothing else in the file.
  3. Run Lint locally and record the versions and their sources in `DONE.md`.

#### 012-user-docs
- **Status:** to do
- **Depends on:** 013-hostrun-run, 022-sandboxinit-controlling-terminal (both done)
- **Touches:** README.md
- **Goal:** User documentation as required by *Runtime and deployment* in `docs/ARCHITECTURE.md`.
- **Acceptance criteria:**
  - `README.md` covers:
    - the warning, stated prominently
    - the name's story, opening with Lucknor's full epigraph and the sentence from `docs/VISION.md` (the current README already has the epigraph and a *Why masen* section; keep or improve them)
    - installation outside any project folder, plus build commands and requirements
    - the CLI (`--profile`, `--mount`, `--dry-run`), the exit codes and the reserved names `__init`/`__connect`
    - profile format and location, required permissions and the `chmod`/`chown` fixes, and the 1 MiB profile size limit
    - the default view, mount modes, default-path replacement and refused paths
    - the network allowlist, IPv6 entries in brackets (`[::1]:8080`), and that internal addresses are reached only by allowing the address itself (`127.0.0.1:8080`, not `localhost:8080`)
    - the refused-request list after the run: what it shows (at most 100 entries plus a count of the rest), the extra entry `- control channel` with a count when the control channel refused connections from the sandbox (invalid descriptors or more than 256 open connections), and that an allowed request that fails upstream (name not resolved, connection failed) gets `502` and is not listed. The README doesn't describe where in the list that entry appears (023 changes its position).
    - terminal sessions: with a terminal attached, the program gets a new pseudo-terminal as its controlling terminal and runs as its foreground process group, so `/dev/tty`, password prompts and job control work, while the host terminal itself never enters the sandbox
    - how ssh finds host keys (`known_hosts`), and that the home folder is an empty, writable in-memory folder discarded after the run
    - the threat model and known limitations, including terminal escape sequences and the advice to disable OSC 52
  - Statements match the implemented behaviour on `main` at the time of writing.
- **Tests:** Lint (no code change expected).
- **Plan:**
  1. Read `docs/VISION.md`, `docs/ARCHITECTURE.md` and the code on `main` for each statement (exit codes in `internal/hostrun/run.go`, refusal messages in `internal/profile` and `internal/hostrun/checks.go`, the safe environment list in `internal/spec/env.go`, the hidden `/etc` list in `internal/spec`, the refusal list in `internal/summary/refusals.go` and `internal/hostrun/run.go`).
  2. Write the sections in the order of the criteria, with a short profile example (the architecture's schema) and a `--dry-run` example. Where the code and the architecture differ, follow the code and record the difference in `DONE.md` for the Planner.
  3. Check every command in the README (build, `--dry-run` on a sample profile) by running it locally, and record that in `DONE.md`.

#### 023-hostrun-control-refusal-entry
- **Status:** to do
- **Depends on:** 013-hostrun-run (done)
- **Touches:** internal/hostrun/run.go (`toSummary` only), internal/hostrun/run_test.go
- **Goal:** Never drop the control channel's refusal entry from the after-run list. 013's `toSummary` appends the `- control channel` entry after the proxy's list. When the proxy already recorded 100 distinct refusals, `summary.PrintRefusals` cuts the list at 100 and counts the cut entry as 1 in "and N more", so the entry disappears and its count is lost exactly when a sandbox floods the proxy.
- **Acceptance criteria:**
  - When the control listener refused connections (count > 0), the after-run list always shows the `- control channel` entry with its full count, also when the proxy recorded 100 distinct refusals.
  - The list passed to `PrintRefusals` has at most 100 entries, so `PrintRefusals` never cuts it. When the control entry pushes the proxy's entries over 100, the proxy entries that don't fit are dropped and their `Count`s are added to `others`, so "and N more" still counts requests, as the proxy's own `others` does.
  - Below the cap, and when the count is zero, the output is unchanged apart from the position of the control entry, if the Developer moves it.
  - Unit tests in `run_test.go` cover: 100 proxy entries plus a control count (the control entry is present with its count, the dropped entry's `Count` is in `others`), 99 entries plus a control count (nothing dropped), and a zero count (no entry), on top of the existing `TestToSummary` and `TestToSummaryRefusedConns`.
  - No change to `internal/summary/`, `internal/proxy/` or any other file.
- **Tests:** Lint, Unit, Integration (locally `go test -tags integration -count=20 ./...`). Race runs in CI only.
- **Plan:**
  1. In `toSummary`, put the control entry first (or keep it last and reserve its slot); declare the cap of 100 as a constant in `run.go` with a comment that it matches `summary`'s cap (`summary` doesn't export it, and this feature doesn't change `summary`).
  2. When the proxy list plus the control entry exceeds the cap, drop proxy entries from the end and add their `Count`s to `others`.
  3. Extend the unit tests as in the criteria and run the scopes.

## Decisions
- **`go.mod` and `go.sum` are written once, by 001.** All three allowed modules are pinned up front, so no later feature edits these shared files. Later features must not run `go mod tidy` or change module versions. If one has to, it records this under *Deviations*. Because nothing imported them yet, 001 left the three `require` lines marked `// indirect`. The Planner checked on 2026-12-05, on 001's branch, that a package importing all three builds and vets without any change to `go.mod` or `go.sum` (`go.sum` already has the full module hashes), and that `go mod tidy` then only removes the `// indirect` comments. That cosmetic cleanup was done once, by 011-hostrun-cli: verified on `main` (0981c49), its `go.mod` change removes only the three comments, with no version, `go` line or `go.sum` change (011's `DONE.md` calls it "golang.org/x/term added", which is inaccurate: the module was already required). No later feature changes `go.mod` or `go.sum`.
- **Go version: `go 1.24.0` floor in `go.mod`, current stable Go for building and CI** (now in `docs/ARCHITECTURE.md`, *Tech stack*). The floor matches Debian 13's Go. So the modules are pinned to the newest versions that still declare `go 1.24.0` (x/sys v0.41.0, x/term v0.40.0, yaml v3.0.6; checked on 2026-12-05), because the latest x/sys and x/term need Go 1.26. CI uses `go-version: stable`, not the floor: the latest `govulncheck` (x/vuln v1.10.0) needs Go 1.26, and it reports standard-library vulnerabilities of the Go it runs with. Locally, developers use go1.27.4. Nothing in CI checks the floor itself; the pinned module versions keep it honest. The floor is raised only under the architecture's *Vulnerability findings* rule (a called vulnerable symbol).
- **`spec` and `profile` don't import each other.** Each declares its own plain data types, and `hostrun` maps profile data to `spec` input. This lets them be built in parallel. Now part of the architecture's *Key decisions* ("Packages are connected only through `hostrun`", 40958e4).
- **Stub role packages in 001.** `cmd/masen` is written once, and 006, 010 and 011 replace their stubs without touching it.
- **`hostrun` is split** into 011 (CLI, checks, dry-run) and 013 (the real run). 011 put the run entry point (`runConfig` and the stub `run`, which returns 125 with "not implemented") alone in `internal/hostrun/run.go`. 013 replaces that file and adds new files. Its only change to 011's other files is removing `TestRealRunStub` from `hostrun_test.go`, which tests the stub's behaviour; 013 keeps its descriptor check in its own tests.
- **`--dry-run` prints the `bwrap` command line to stderr**, after the summary, like all other masen output, so the program's stdout stays untouched in every mode. The architecture doesn't name the stream; this is the plan's choice for 011.
- **`hostrun` uses `x/term` for one terminal check.** 011 decides colour with `summary.UseColor`, which needs to know whether stderr is a terminal. `internal/term` doesn't export such a check, so 011 calls `golang.org/x/term.IsTerminal` (a module already required). The architecture now lists `x/term` among `hostrun`'s dependencies, with the colour check (40958e4); 011's follow-up is resolved.
- **End-to-end tests come after the components**, split by topic into separate files (014 to 017). Each relies on the harness from 013 and adds its own helpers in its own file.
- **Ids are numbered by creation, not by priority.** 018-ci-race and 019-profile-ipv6-brackets, added after the architecture update in 7a2fd96, were P3; 020-profile-ipv6-zone, added from 019's follow-up, was P4 next to 011; 021-ci-actions-node24 is P7 next to the end-to-end features; 022-sandboxinit-controlling-terminal, added from 013's end-to-end finding, is P6, alone, and moved every other open feature to P7; 023-hostrun-control-refusal-entry, added from 013's verification, is P7.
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
- **018's Race step is verified green on GitHub.** The first real run, on 4965644 (all P1 to P3 features), passed every step including `Race` (GitHub Actions run 47786826465). Run 48299472932, on 1b70d07 (after 011, 013 and 022), passed `Race` again, now including `hostrun`'s run code, the relay integration test and 022's `sandboxinit` change (every package `ok` in the step's log). After each later merge, the user checks the `Race` step again. Any race it reports becomes a fix feature in the next priority, planned by the Planner from the CI output.
- **The 1 MiB profile size limit** from 003 is now part of `docs/ARCHITECTURE.md` (profile refusals and the Unit scope). 012 documents it.
- **Bare IPv6 allow entries are refused by `profile`, by 019.** 003 accepted `::1` without brackets while 002 refused it. The architecture now requires `profile` and `spec` to apply the same rule, so the error names the profile's path. `profile` is closed, so the change is a new small feature, 019-profile-ipv6-brackets, in P3; 011 depends on it and tests the exit code.
- **IPv6 zones in allow entries are refused, and `profile` changes to match `spec`, by 020.** 019 found that `profile` accepts `[fe80::1%eth0]` while `spec.ParseAllow` refuses it. `spec` is right: the proxy compares and dials canonical addresses, a zone has no meaning for it, and `fe80::/10` is filtered anyway. So `profile` changes, in the small feature 020-profile-ipv6-zone. 011 doesn't depend on it: until 020 is merged, such an entry is still refused, by `spec`, only without the profile's path.

- **012-user-docs moves to P6, after 013.** The README must match the behaviour on `main`, and the run itself (exit codes, the pseudo-terminal, signals, the refused-request list) exists only once 013 is merged. 012 now depends on 013 instead of 011. P5 has only 013, because every other open feature depends on it. It later moved to P7, after 022, with the other features that follow 013 (see the 022 decision below).
- **Node.js 20 deprecation in CI is a separate chore, 021, in P7.** GitHub Actions warns that `actions/checkout@v4` and `actions/setup-go@v5` run on the deprecated Node.js 20. The fix touches only `.github/workflows/ci.yml`, which 013 also edits in P5 (the `e2e` job), so 021 comes after 013 and updates both jobs at once. It keeps depending on 013 for that reason, even though it has nothing to do with the run. It also depends on 022, so its "first CI run after the merge passes" check runs against a green `e2e` job. No other P7 feature touches the workflow.
- **Asynchronous state: wait, don't sample.** The rules are now in `docs/ARCHITECTURE.md` (*Testing scopes*, 40958e4), and `control`'s ordering contract covers `Started()` and `Done()`; Developers follow those, and this plan doesn't repeat them. History: 004's `TestConnectionCap` (fixed in dd93b86) and 010's `TestStartedSentBeforeLookup` (fixed in 0981c49; before, it failed about 1 in 4 full `-count=20` integration runs under parallel load; afterwards 5 such loops passed). 013's `run` applies the rule in production code.
- **The controlling-terminal fix is 022, alone in P6 after 013; the CI `e2e` job was red in between (resolved).** 013's `TestTrueUnderPTY` fails under real bubblewrap (`masen: init: controlling terminal: operation not permitted`, exit 125). `internal/sandboxinit` is closed (010), and 013's plan keeps the failing test and leaves the fix to a new feature. So from 013's merge until 022's merge, the CI `e2e` job on `main` is expected red because of that one test; this is not a reason to hold or revert 013. While it lasts, the Planner's verification judges the End-to-end scope with that test as the only expected failure. 022 runs alone in P6 (the user's choice, over running it in parallel with 014, 015, 017 and 021): it turns `main`'s `e2e` job green before the rest starts, so every later end-to-end feature and the CI chore are built and verified against a green End-to-end scope, and a red `e2e` run after their merges points at them. All six remaining features (012, 014, 015, 016, 017, 021) are in P7 and depend on 022 as well as 013; 012 (documents terminal behaviour) and 016 (tests it, against the layout 022 records) need 022's result directly. 022 may change only `internal/sandboxinit/` (and `internal/bwrap/` within what the architecture allows); a fix that weakens `--new-session` goes to the Architect first. Outcome: the run for 950eb9d (013) had the `e2e` job red with `TestTrueUnderPTY` only, as expected; 022 found the cause (bubblewrap calls `setsid` itself and then forks, so `__init` is inside bubblewrap's session without leading it, and `TIOCSCTTY` fails with `EPERM`) and fixed it within `internal/sandboxinit` (`__init` calls `setsid` unless it already leads a session, then `TIOCSCTTY`; 010's accept-on-`TIOCGPGRP` exception removed). `--new-session` is unchanged. The run for 1b70d07 (48299472932) is green in both jobs. The architecture's sentence "bubblewrap's `--new-session` already gave it a new session" (*`internal/sandboxinit`*) is wrong; reported to the user for the Architect.
- **013's implementation choices, verified on `main`.** The control listener's refused count is its own list entry (method `-`, host `control channel`, reason "connection from the sandbox refused (invalid descriptor or over 256 open connections)"), only when non-zero; the proxy's `others` stays the proxy's number. 012 documents this. `Serve` returning `net.ErrClosed` (the channel closed before `p.Close`) counts as a normal end, like `http.ErrServerClosed`. The forced setup failure in the smoke test is a `bwrap` wrapper script first on `PATH` that adds an invalid option. The fake `bwrap` in `run_integration_test.go` reads only the requested number of data descriptors. Verification found one gap: the control entry is appended after the proxy's list, so with 100 proxy entries `PrintRefusals` cuts it and counts it as 1. The rest of 013 meets its criteria, so 013 is closed as done and the gap is the small fix feature 023 in P7, next to the others (it touches only `toSummary` and its tests).
- **End-to-end features share one package, not the harness.** 013 built `e2e/harness_test.go` and `e2e/smoke_test.go`. The P7 end-to-end features don't change either file, so they can run in parallel; helpers the harness lacks (another working folder, extra host environment, starting masen without waiting, test servers) go into each feature's own file. Since all files are package `e2e`, each feature prefixes its new identifiers (`fs`, `net`, `proc`, `ref`), so parallel branches can't break each other's build with duplicate names. A helper two features both need is written twice rather than shared; moving common helpers into the harness can be a later chore.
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
- 013-hostrun-run: done (merged in 950eb9d; `TestTrueUnderPTY` fixed by 022; control-channel entry lost beyond the 100-entry cap, fixed by 023-hostrun-control-refusal-entry)
- 018-ci-race: done (merged in d5d9f99; Race step verified green on GitHub in run 47786826465 for 4965644, see *Decisions*)
- 019-profile-ipv6-brackets: done (merged in 9d526df; zone follow-up in 020-profile-ipv6-zone)
- 020-profile-ipv6-zone: done (merged in efd72aa)
- 022-sandboxinit-controlling-terminal: done (merged in 1b70d07; CI green in both jobs, run 48299472932)
