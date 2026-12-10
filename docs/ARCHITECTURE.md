# Architecture

## Overview
masen is a single static Go binary that runs a program inside a bubblewrap (`bwrap`) sandbox. One binary plays three roles:

1. **Host side** (`masen [--profile NAME] [--mount PATH[:mode]]... [--dry-run] <binary> [args...]`):
   - loads and checks the profile
   - resolves the mounts
   - prints the warning and the summary to stderr
   - starts the filtering proxy in-process
   - allocates a pseudo-terminal when a terminal is attached
   - runs `bwrap`, relays the terminal, forwards signals, and exits with the program's exit code

   The same role also edits profiles: `masen --edit [--profile NAME]` opens the profile in the user's editor on the host, checks the edited text and saves it atomically. For a profile that doesn't exist yet, a checkbox menu on the terminal first lets the user pick built-in starting profiles (`Claude`, `Codex`), whose texts are compiled into the binary and merged into the editor's first text. No sandbox starts (see *Editing profiles* under `internal/hostrun`).
2. **Sandbox init** (`/run/masen/masen __init ...`): the first program bubblewrap starts inside the sandbox. It takes the pseudo-terminal as its controlling terminal and runs the relay on `127.0.0.1:3128`, which hands every connection to the host-side proxy. It then starts the real program and passes its exit code back.
3. **SSH connect helper** (`/run/masen/masen __connect HOST PORT`): the `ProxyCommand` that ssh clients inside the sandbox use. It opens an HTTP `CONNECT` tunnel through the relay.

The sandbox has its own user, PID, IPC, UTS, cgroup and network namespaces.
- **Network:** it has only loopback and no DNS. The only way out is a socket that masen passes in as a file descriptor, so no file is ever created on the host. On the host, the proxy allows only allowlisted host names and ports, and checks resolved addresses against internal ranges.
- **Filesystem:** the sandbox sees the current folder read-write; `/usr`, `/etc` and the `/bin`, `/sbin`, `/lib`, `/lib64` links read-only, with a short list of sensitive `/etc` files hidden; a private `/tmp`, `/run`, `/dev` and `/proc`; an empty in-memory home folder; and whatever the profile or `--mount` adds. Host services on abstract Unix sockets (such as X11 or some D-Bus setups) are unreachable too, because abstract sockets belong to the network namespace.
- **Configuration:** profiles live under `~/.config/masen/` and are not visible inside the sandbox unless the user mounts them (`ro` or `overlay` only).

How this serves the vision's goals:
- Filesystem and network isolation come from bubblewrap plus the proxy.
- The configuration stays on the host, and the summary on every run shows everything that is granted.
- The design is small enough to audit: eleven small internal packages and three third-party modules.

## Tech stack
| Area | Choice | Reason |
|---|---|---|
| Language | Go 1.24 or newer (`go.mod` `go 1.24.0`); CI builds with current stable Go | Required by the vision. 1.24 is Debian 13's version, so masen builds with the distribution's Go. Modules are pinned to versions that still declare `go 1.24.0` or lower. The floor is raised only when a security fix requires it (see *Vulnerability findings* under *Testing scopes*). |
| Build | `CGO_ENABLED=0`, `-trimpath`, static binaries for `linux/amd64` and `linux/arm64` | One binary with no runtime dependency besides bubblewrap, and it can be bind-mounted into the sandbox and run there unchanged. |
| Sandbox | bubblewrap, unprivileged (non-setuid), found on the host `PATH` | Required by the vision. 0.11.0 or newer is needed only when a profile uses `overlay` (`--overlay-src`/`--tmp-overlay`). |
| Profile format | YAML, decoded with `go.yaml.in/yaml/v3` and `Decoder.KnownFields(true)` | The user chose YAML. This is the YAML organization's maintained fork of the archived `gopkg.in/yaml.v3`. Its v3 API is frozen and gets security fixes only. Strict decoding turns unknown keys into errors; `Decoder.KnownFields` is confirmed in v3.0.6. |
| CLI parsing | Go standard library `flag`, with `flag.ContinueOnError` | Only `--profile`, the repeatable `--mount` (a custom `flag.Value`), `--dry-run` and `--edit`. Parsing stops at the first argument that isn't an option, so the program's arguments pass through unchanged. `ContinueOnError` lets masen choose the exit codes itself. |
| Terminal raw mode | `golang.org/x/term` | The user chose it. Maintained by the Go team. Used by the pseudo-terminal relay and by the `--edit` starting-profile menu (`MakeRaw`, `Restore`, `GetSize`, `IsTerminal`), so the menu needs no new module and no TUI library. |
| Syscalls (pseudo-terminal, `ioctl`, `SCM_RIGHTS`, `prctl`) | `golang.org/x/sys/unix` | Maintained by the Go team and already a dependency of `x/term`. Replaces the frozen `syscall` package and avoids adding `creack/pty`. |
| HTTP proxy | Go standard library `net/http`, `net/http/httputil` (`ReverseProxy` with `Rewrite`) | A mature HTTP/1.1 implementation with hijacking for `CONNECT`. No third-party proxy library to audit. |
| Name resolution | Go's pure-Go resolver (`net.Resolver`, because `CGO_ENABLED=0`) | Runs on the host side only, so the sandbox never resolves names. |
| CI | GitHub Actions (`ubuntu-latest`) | The repository is on GitHub. Runs lint, `govulncheck`, unit, integration and end-to-end tests, and the cross-builds. |
| Vulnerability scanning | `govulncheck` (`golang.org/x/vuln`), run as a tool, not a dependency | Checks masen's code and its few modules against the Go vulnerability database. |

Third-party Go modules are limited to `go.yaml.in/yaml/v3`, `golang.org/x/term` and `golang.org/x/sys`. Adding another needs a *Key decisions* entry.

## Components
All code lives in one Go module. `cmd/masen` is the only `main` package, and everything else is under `internal/`.

### `cmd/masen` (entry point)
- **Responsibility:** dispatches on `os.Args[1]`.
  - `__init` runs the sandbox init.
  - `__connect` runs the SSH connect helper.
  - Anything else runs the host-side CLI.

  The two reserved names are documented, so a program literally named `__init` or `__connect` can't be started directly.
- `--edit` needs no change here: it is an option of the host-side CLI, parsed in `internal/hostrun`.
- **Depends on:** `internal/hostrun`, `internal/sandboxinit`, `internal/connect`.

### `internal/hostrun` (host-side orchestration)
- **Responsibility:**
  - Parses flags with `flag` (`ContinueOnError`).
    - `-h`/`--help` prints usage and exits 0.
    - A usage error (an unknown option, a missing `<binary>`, a bad profile name) prints usage and exits 125.
    - `--edit` is a boolean option. With `--edit`, a `--mount`, `--dry-run` or any argument left after the options (a program) is a usage error: masen prints `masen: --edit takes only --profile` and the usage, and exits 125. Parsing still stops at the first argument that isn't an option, so `masen ls --edit` runs `ls` with the argument `--edit`. `-h` wins over `--edit`, as over every option.
  - **Refuses unsafe current folders.** masen refuses to start when the current folder (resolved physical path) is:
    - `$HOME` or any ancestor of `$HOME`
    - `/`, `/usr`, `/etc`, `/proc`, `/dev`, `/sys`, `/run` or `/tmp` itself
  - **Refuses replaceable executables.** masen refuses to start when the resolved `bwrap` executable or the resolved masen executable (`os.Executable` plus `EvalSymlinks`) lies inside the current folder or inside any `rw` mount. The agent could otherwise replace them for the next run.
  - Every refusal names the path and how to fix it, like the profile refusals.
  - Calls `profile` to get a validated profile, and `spec` to build the sandbox spec.
  - When `overlay` is used, checks the bubblewrap version (0.11.0 or newer), refuses a setuid `bwrap`, and checks the kernel release (`uname`, 5.11 or newer). Without `overlay`, nothing extra is executed before the run, which keeps startup fast.
  - Prints the warning and summary through `summary`.
  - On `--dry-run`, runs every check and refusal exactly as for a real run (a refusal exits 125), prints the warning, the summary and the `bwrap` command line, and exits 0 without starting anything.
  - Otherwise:
    - creates the control `socketpair`
    - starts `proxy`
    - sets up `term` when a terminal is attached
    - starts `bwrap` with the extra file descriptors, in its own process group (`Setpgid`), so signals from the host terminal reach masen only and masen decides what to forward
    - forwards `SIGINT`, `SIGTERM`, `SIGHUP` and `SIGQUIT` over the control channel
    - waits for `bwrap`, then for the control listener's `Done()` (bounded), and only then reads `Started()` (see `control`)
    - closes the proxy, lets `term` flush and restore the terminal, prints the list of refused requests, and exits
  - **Colour:** decides once whether to colour output, with `summary.UseColor`, from whether stderr is a terminal (`x/term`) and `NO_COLOR`.
  - **Exit codes:**
    - the program's own exit code
    - 128+N if the program was killed by signal N
    - 126 if the program can't be executed, 127 if it isn't found (reported by `__init`)
    - 125 for masen's own errors and usage errors, such as a bad profile, a missing path, an unsafe current folder or a missing `bwrap`
    - 125 also when the sandbox setup fails. masen tells setup failures apart from the program's exit codes by the `started` message from `__init` (see `control`). If `bwrap` exits before `started` arrives, the run failed during setup, whatever `bwrap`'s exit code was, and masen shows `bwrap`'s error output.
- **Interfaces:** the CLI `masen [--profile NAME] [--mount PATH[:mode]]... [--dry-run] <binary> [args...]` and `masen --edit [--profile NAME]`; in Go, `Main(args []string) int`.
- **`--mount PATH[:mode]`:**
  - **Repeatable.** Each value adds one mount on top of the profile's mounts, for this run only.
  - **Parsing:** if the text after the last `:` is a valid mode (`hide`, `ro`, `overlay`, `rw`, `dev`), it is the mode. Otherwise the whole value is the path and the mode is `ro`, so paths containing `:` still work. `~` and relative paths are resolved like profile entries.
  - **Checks:** command-line mounts go through exactly the same checks as profile mounts:
    - the path must exist
    - the refused mount paths: `/`, `/proc` and below, `/dev`, `/tmp` and `/run` themselves, `/run/masen` and below, `/etc/ssh/ssh_config`, and the nodes of the sandbox's own `/dev` (see `spec`)
    - the device rules: `dev` only on a device node, and only `dev` on a device node (see `spec`)
    - the symlink check: no symlink in the path, or on the way to it, inside the current folder or an `rw` mount (see `spec`)
    - a destination that duplicates any other mount, from the profile or the command line, is an error (no silent override)
    - the profile-folder overlap check
    - the refused-executable check
    - rename protection

    Without a profile, `--mount` adds to the defaults.
- **Editing profiles (`--edit`, in `internal/hostrun/edit.go`):** like `crontab -e`. The steps, in order:
  1. **Which profile.** With `--profile NAME`, `NAME.yaml`; the current folder isn't needed. Without it, the current folder's `project-<hash>.yaml`, from `profile.PhysicalCwd`. None of the run's folder checks apply: no refused current folders, no overlap check, no executable checks, no `bwrap` lookup. `--edit` works in every folder.
  2. **Checks before the editor.** `profile.ReadForEdit` runs the same file and folder checks as a run (see `internal/profile`). A refusal prints the same message, naming the path and the fix, exits 125, and neither the menu nor the editor starts. The content of an existing profile is not decoded here, so a profile that is invalid can still be opened and fixed. Right after this step masen starts catching signals (see *Signals* in step 5).
  3. **The starting text of a new profile.** Only when the profile doesn't exist (`Exists` false); an existing profile skips this step and opens as it is.
     - **The menu is shown only when stdin and stderr are both terminals** (`x/term.IsTerminal` on each). Otherwise there is no menu and the text is the empty template (`profile.Template`). This is what every existing `--edit` test and pipe-driven use gets, since their stdin is a pipe, a file or `/dev/null`.
     - **On a terminal,** masen calls `menu.Run` (see `internal/menu`) with one row per built-in starting profile in `profile.Starters()` order (`Claude`, `Codex`), none selected, the profile path (escaped) in the title line, the colour decision, and the signal channel. Nothing has been created yet: no editing folder, no profile folder.
     - **Result:**
       - After the menu returns, `hostrun` prints one line on stderr: `masen: starting from Claude, Codex` (the `Name`s of the picked starters, in menu order) or `masen: starting from the empty template`; on cancel or a signal it prints only its abort message.
       - Enter with rows selected: the text is `profile.StarterText(name, cwd, picked)`, the merged text of the picked starters (see *Starting profiles* under `internal/profile`), and masen remembers that the text came from starters (for step 6).
       - Enter with nothing selected: the empty template, as without a terminal.
       - Cancelled (Esc, Ctrl-C, Ctrl-\, Ctrl-D, or end of input on the terminal): masen prints `masen: cancelled; <path> not changed` and exits 125. Nothing was created.
       - Interrupted by one of the four caught signals: `masen: received SIGTERM; <path> not changed` (with the signal's name), exit 125, like every other abort by signal.
       - An error from the terminal (raw mode can't be set, a read fails other than at end of input): `masen: <error>; <path> not changed`, exit 125. There is no silent fallback to the empty template, so a broken terminal is visible.
     - In every case `menu.Run` has restored the terminal before it returns (see `internal/menu`).
  4. **The editing copy.** masen creates a private folder with `os.MkdirTemp("", "masen-edit-")` (under `$TMPDIR`, else `/tmp`; mode 0700) and in it the file `NAME.yaml` (the same base name as the profile, so editors pick YAML highlighting), created with `O_CREAT|O_EXCL|O_NOFOLLOW` and mode 0600. It holds the profile's current bytes, or the starting text from step 3 for a profile that doesn't exist yet. The whole folder is removed on every exit path: success, refusal, invalid text, editor failure, a caught signal in any step (see *Signals* in step 5), and a panic (deferred). The one exception is a conflict at save time (step 8). A `SIGKILL` leaves it behind; nothing in it is secret, since profiles hold no secrets.
  5. **The editor.**
     - The editor string is `$VISUAL` if it is set and not blank, else `$EDITOR` if set and not blank, else `vi`.
     - The string is split on white space (`strings.Fields`) into the command and its arguments, and the copy's path is appended as the last argument. So `VISUAL="code --wait"` runs `code --wait /tmp/masen-edit-.../NAME.yaml`. No shell is involved: quotes and `$` have no meaning, and an editor whose path contains a space needs a wrapper script or a symlink (stated in the README).
     - The command is found with `exec.LookPath` on the host `PATH`. If it isn't found, masen exits 125 naming the editor and the variable it came from, for example `masen: editor "hx" (from $EDITOR) not found: install it or set VISUAL or EDITOR`.
     - The editor runs on the host, not in a sandbox: it is the user's own program, and it inherits masen's environment, current folder, and stdin, stdout and stderr unchanged. masen allocates no pseudo-terminal and doesn't touch the terminal mode, so the editor gets the real terminal and controls it itself. It runs in masen's process group, so it stays in the terminal's foreground group.
     - **Signals:** masen catches `SIGINT`, `SIGQUIT`, `SIGTERM` and `SIGHUP` with `signal.Notify` from the end of step 2 until masen exits, so before the menu and before the editing copy exists. It never uses `signal.Ignore`, whose `SIG_IGN` the editor would inherit; signals caught with `Notify` are reset to the default in the editor. Default handling is never restored during `--edit`, so no signal can kill masen and leave the copy behind or the terminal in raw mode.
       - **During the menu (step 3):** the terminal is in raw mode, so Ctrl-C and Ctrl-\ don't make signals; they arrive as bytes, and the menu treats them as cancel. A signal from elsewhere (`kill`, a closed terminal's `SIGHUP`) wakes the menu, which restores the terminal and returns; masen prints `masen: received SIGHUP; <path> not changed` and exits 125 with nothing created.
       - **While the editor runs:** `SIGINT` and `SIGQUIT` are dropped, because the terminal already delivers them to the editor, which handles them itself (vi uses Ctrl-C). `SIGTERM` and `SIGHUP` are forwarded to the editor. Once it has exited, masen treats the edit as aborted: nothing is saved, the copy is removed, and it prints `masen: received SIGTERM; <path> not changed` (with the signal's name), exit 125.
       - **At the `save it unchanged? [y/N]` prompt (step 6) and the `edit again? [y/N]` prompt (step 7):** any of the four signals aborts at once. masen removes the copy, prints `masen: received SIGINT; <path> not changed` (with the signal's name) and exits 125. The stdin line is read in a goroutine, and masen waits for whichever comes first, the line or a signal, so a blocked read can't delay the abort.
       - **Between steps** (reading, checking, saving): a signal is acted on at the next step boundary, the same way. `profile.Save` is never interrupted. If a signal arrives during a save that then succeeds, masen prints `saved <path>` and exits 0, because the profile did change.
     - **The editor exits non-zero or is killed by a signal:** the edit is aborted, like `git commit`: masen prints `masen: editor exited with status N; <path> not changed`, saves nothing, offers no reopen, and exits 125.
  6. **Reading the result.** masen opens the copy again by path with `O_NOFOLLOW` (many editors save by writing a new file and renaming it, so a descriptor from step 4 could be stale), checks it is a regular file, and reads it through the 1 MiB limit. If the bytes equal what was written in step 4, nothing was changed:
     - **The text came from the empty template, or from an existing profile:** masen prints `masen: no changes, <path> not saved`, creates and changes nothing, and exits 0. This also covers quitting without saving, so a new profile from the template is created only when the user actually wrote something.
     - **The text came from built-in starting profiles (step 3):** masen asks on stderr `save it unchanged? [y/N] ` and reads one line from stdin the same way as the `edit again?` prompt (in a goroutine, raced against the signals). `y` or `yes` (case-insensitive) continues with step 7, so the unchanged text gets the usual checks and the usual save. Anything else, including end of input, prints `masen: no changes, <path> not saved` and exits 0, with nothing created. A signal aborts with 125 (see *Signals*). The comparison is always with the text written in step 4, also after an `edit again?` reopen, so a user who reverts their changes to the starting text is asked too. Since every starter combination passes the checks (see *Testing scopes*), `y` never leads to `edit again?`.
  7. **Checking the text.** `profile.Parse` (format, one document, unknown fields, modes, allowlist syntax, `env` name syntax, the 1 MiB limit), then `spec.Check` (duplicate paths after expanding `~` and cleaning, `~user`, refused mount paths, `env` names masen sets itself). Checks that depend on the current folder don't run (see `spec.Check`). If either fails, masen prints `masen: <path>: <error>` and asks on stderr `edit again? [y/N] `. It reads one line from stdin: `y` or `yes` (case-insensitive) opens the editor again on the same copy, with the user's text, not the original; anything else, including end of input, declines. Declining prints `<path> not changed` and exits 125; the profile on the host is untouched, and a missing profile stays missing.
  8. **Saving.** `profile.Save` (see `internal/profile`) re-runs the checks, creates missing folders, refuses when the profile changed on the host since step 2, and replaces the file atomically. On success masen prints one line, `saved <path>`, escaped like every path masen prints, and exits 0. It prints no warning and no summary. If the profile changed on the host while the editor was open (a `*profile.Conflict`), masen doesn't save, keeps the editing copy and its folder, and prints `masen: <path> changed while you were editing; your text is in <copy>`, then exits 125, so the user can merge by hand.

  Exit codes: 0 for a save and for no changes (including declining `save it unchanged?`); 125 for everything else (usage, refusals, a cancelled menu, terminal errors in the menu, editor failures, invalid text declined, conflicts, aborts by signal).

  **Injection for tests:** `editEnv` gains `isTerminal func(*os.File) bool` and `menu func(...) (menu.Result, error)`, next to the existing `getenv`, `lookPath` and `notify`, so the hostrun integration tests can drive both branches of step 3 without a terminal; one test also runs the real menu on a pseudo-terminal (see *Testing scopes*).

  **Inside a sandbox** nothing special is needed. The profile folder isn't there unless mounted, and then only `ro` or `overlay`, so a save fails or lands in memory. A profile created in the sandbox's empty home goes away with it.
- **Mapping between packages:** `hostrun` is the only package that connects the others. It maps the profile's data into `spec.Input`, and the proxy's refusal records (plus the control listener's count of refused descriptors) into `summary.Refusal`, so `spec` doesn't import `profile` and `summary` doesn't import `proxy`. The control listener's count is its own entry (method `-`, host `control channel`), added only when it isn't zero, and `PrintRefusals`' 100-entry cap never cuts it.
- **Depends on:** `profile`, `spec`, `bwrap`, `summary`, `proxy`, `control`, `term`, `menu`, `x/term`. `--edit` adds `menu` and standard-library packages (`os/exec`, `os/signal`).

### `internal/profile` (locating, checking and decoding profiles)
- **Responsibility:**
  - **Location:**
    - The directory is `$HOME/.config/masen/`. `$HOME` must be absolute. `XDG_CONFIG_HOME` is not honoured.
    - `--profile NAME` selects `NAME.yaml`. `NAME` must match `^[A-Za-z0-9][A-Za-z0-9._-]*$`, and a missing named profile is an error.
    - Without `--profile`, the profile is `project-<hash>.yaml`. `<hash>` is the first 32 hex characters (128 bits) of the SHA-256 of the current folder's absolute physical path (`filepath.EvalSymlinks(os.Getwd())`). If that file doesn't exist, the defaults apply: no extra mounts, no network, no extra environment. The summary prints the expected path so the user can create it.
  - **Profile file checks.** masen never opens anything that isn't a regular file, because opening a FIFO without a writer blocks forever, and opening a device can have side effects:
    1. `Lstat` the path first. A symlink, FIFO, socket, device or folder is refused here, without being opened.
    2. Open it with `O_RDONLY|O_NOFOLLOW|O_NONBLOCK|O_NOCTTY|O_CLOEXEC`. `O_NOFOLLOW` refuses a symlink that appeared after step 1, and `O_NONBLOCK` makes the open return immediately even if the path was swapped for a FIFO in between.
    3. `fstat` the descriptor. It must be a regular file with the same device and inode as in step 1; otherwise the profile is refused as "changed while being checked". `O_NONBLOCK` is then cleared before reading.

    So the descriptor that is read is the one that was checked. This one function serves `Load`, `ReadForEdit` and `Save`. masen refuses the profile when:
    - it isn't a regular file
    - it has more than one hardlink (`st_nlink > 1`)
    - it isn't owned by the user
    - any group or world write bit is set (`mode & 0022 != 0`)
    - it is larger than 1 MiB (it is read through a limit, so a huge file can't exhaust memory)

    So 0644 or stricter (0600, 0640, ...) is accepted, and execute bits aren't refused.
  - **Folder checks:** every folder from `~/.config/masen/` up to and including `$HOME` (`~/.config/masen`, `~/.config`, `$HOME`) must be owned by the user and have no group or world write bit (0755 or 0700, for example). Folders that don't exist are skipped, and folders above `$HOME` aren't checked.
  - **Location check:**
    - masen refuses to start when the profile folder `~/.config/masen/` overlaps the current folder or any `rw` mount. Overlap means one lies inside the other, or they are the same.
    - The check runs whether or not the profile folder exists, and whether or not a profile is used, so the agent can't create profiles for its next run or for other projects.
    - The profile folder's path is resolved through symlinks as far as it exists, so a symlinked `~/.config/masen/` or `~/.config` is caught.
    - The check runs after `spec` has resolved the mounts.
  - **Refusal messages:** every refusal names the path and the fix. For example:
    - `chmod go-w ~/.config/masen/foo.yaml`
    - `chown $USER ...`
    - "replace the symlink with a regular file"
    - "remove the extra hardlink"
    - "mount ~/.config ro or overlay instead of rw"
  - **Decoding:** exactly one YAML document, strict decoding, and validation of every value. The `mounts` mapping keeps the file's order.
  - **One set of checks for runs and edits.** The folder checks, the `O_NOFOLLOW` open, the file checks on the descriptor and the size limit are one internal function, used by `Load`, `ReadForEdit` and `Save`. Decoding is `Parse`, used by `Load` and by `hostrun` for edited text. No check exists twice.
  - **Editing support (`internal/profile/edit.go`, `internal/profile/template.go`):**
    - `ReadForEdit` runs the checks and returns the current bytes without decoding them, or no bytes and `Exists` false when the file is missing (named or not: `--edit` creates missing profiles).
    - `Template` returns the commented template (see below).
    - `Starters` and `StarterText` provide the built-in starting profiles (see *Starting profiles* below, `internal/profile/starter.go`).
    - `Save` writes a checked text to the profile path:
      1. **Checks again:** the folder and file checks run again, exactly as before the editor, so a profile or folder that someone changed meanwhile into something masen refuses is refused now, before anything is created.
      2. **Folders:** `$HOME` must exist; masen never creates it. Missing `~/.config` and `~/.config/masen` are created with `Mkdir(path, 0700)`, top down. `Mkdir` never follows a symlink at the new path (it fails with `EEXIST`), the umask can only remove bits, and `EEXIST` from a concurrent creator is accepted. The folder checks then run once more on the result. Existing folders are never `chmod`ed.
      3. **Unchanged since the editor opened:** if the profile existed, it must still be the same file (same device and inode from `fstat` on the `O_NOFOLLOW` descriptor) with the same bytes as `ReadForEdit` returned; if it didn't exist, it must still not exist. Otherwise `Save` returns a `*Conflict` and writes nothing.
      4. **Write a new file next to it:** `os.CreateTemp(dir, ".NAME.yaml.*")` in the profile folder (`O_CREAT|O_EXCL`, so it never opens an existing file or follows a symlink), `Fchmod` to the final mode, write, `Fsync`, close. The final mode is 0600 for a new profile, and the old file's permission bits (`mode & 0777`) for an existing one, so replacing the file never changes its permissions. The owner is the user either way, as the checks required.
      5. **Put it in place atomically:** for an existing profile, `rename` over it; `rename` replaces the directory entry and never writes through a symlink, so a symlink planted at the path after the checks is replaced, not followed. For a new profile, `link` the temporary file to the profile path and then remove the temporary name: `link` fails with `EEXIST` if the profile appeared after step 3 (reported as a `*Conflict`), where `rename` would overwrite it, and it works on every local file system, unlike `renameat2(RENAME_NOREPLACE)`. Then `Fsync` the folder.
      6. **On any failure** the temporary file is removed, and so are the folders this call created in step 2 (bottom up, with `Remove`, which removes only empty folders). The host is left as it was.

      A small window remains between step 3 and step 5 in which another process of the same user could change the profile; the checks guarantee that only the user can write there, so this guards against the user's own concurrent edits, not against an attacker.
  - **The template** (`template.go`, one Go string constant plus the header line). Everything is a comment, so the text decodes to an empty profile and saving it grants nothing beyond the defaults. The first line names what the file is for: for the current folder's profile, `# masen profile for <folder>` (the physical path, because the file name is only a hash); for a named profile, `# masen profile NAME`. A folder path containing a control character (including a newline, which would end the comment and turn the rest into YAML) is written quoted and escaped with `strconv.Quote`, so the header always stays one comment line. The body, with each key, an example and the five modes (the `dev` lines are new with device support):
    ```yaml
    # masen profile for /home/you/src/myproject
    # (the file name is a hash of that folder's path)
    #
    # Everything is commented out, so this profile grants nothing beyond the
    # defaults: the current folder read-write, read-only system folders, an
    # empty home folder and no network. Remove the '#' to use an entry.
    #
    # mounts: host paths the program can see, at the same path.
    # Modes: hide (replaced by an empty file or folder), ro (read-only, the
    # default), overlay (writable, changes discarded at exit), rw (changes
    # reach the host), dev (device nodes only, e.g. /dev/ttyACM0; the device
    # grants whatever it allows, whatever the mode). Relative paths are
    # relative to the current folder.
    #mounts:
    #  ~/.gitconfig: ro
    #  /dev/ttyACM0: dev
    #
    # allow: hosts the program can reach through the proxy. "host" allows
    # ports 80 and 443; any other port needs "host:port".
    #allow:
    #  - github.com
    #
    # env: names of host variables to pass in. Values are never stored here.
    #env:
    #  - GOFLAGS
    ```
  - **Starting profiles** (`starter.go`, the built-in texts `--edit` offers for a new profile; see step 3 under `internal/hostrun`).
    - **Representation:** Go data, not YAML text, because the merge needs the entries one by one. A `Starter` has a `Name` (the menu row and the text, `Claude`, `Codex`), a `Title` (`Claude Code`, `Codex CLI`), `Verified bool`, and three lists of lines: `Mounts` (`Path`, `Mode`, `Comment`, `Adapt bool`), `Allow` (`Value`, `Comment`) and `Env` (`Value`, `Comment`, `Commented bool`, for alternatives shown as comments, such as `CLAUDE_CODE_OAUTH_TOKEN` instead of the credentials file). Every line has a comment explaining it. `Starters()` returns them in menu order, `Claude` first. There is no `empty` starter: nothing selected means the existing `Template`. Embedded YAML files (`embed`) were not chosen, because the merge would have to decode them and lose the per-line comments.
    - **Content:** the entries of the README's *Running coding agents* examples, with the same paths, modes, hosts and `env` names, in the same order. Lines that depend on the installation (install paths, version numbers in paths) have `Adapt` set, and their comment ends with `adapt`. Every path is a `~` path, no starter has a `dev` entry, and no starter holds a secret value (only `env` names). Both have `Verified` false in v1; it becomes true only through a later feature, after the user's manual run is recorded in the README (038).
    - **`StarterText(name, physicalCwd string, picked []string) []byte`** renders the text for the editor. `picked` holds starter names in menu order; it must not be empty (an empty selection uses `Template`), and an unknown name is a programming error (panic). The text is:
      1. The same header line(s) as the template (shared code: `# masen profile NAME`, or `# masen profile for <folder>` plus the hash line, with control characters quoted).
      2. Lines naming the starters, marking the unverified ones, and asking to adapt: see the example below.
      3. The template's short explanation of the five modes, as comments.
      4. One `mounts:` mapping, one `allow:` list and one `env:` list. Inside each, every picked starter has its own block, opened by a comment line with its name and title, in `picked` order. A mount path that an earlier starter already listed with the same mode is not repeated; its line in the later block is a comment saying `(listed under Claude)`. The same holds for `allow` and `env` values, so `allow` and `env` are unions in menu order without duplicates. Only active entries count as listed: a commented alternative (`Env` with `Commented`) never hides a later starter's active entry with the same name, and a commented alternative already shown, active or commented, isn't shown again. A key whose blocks would hold no active entry (for example `env` with only commented alternatives) is written commented out (`#env:`), so the text never has an empty key.
      Two starters never give one path different modes; a unit test checks every pair (below), so the renderer doesn't need a rule for it and panics if it happens.
    - **Example** (`masen --edit --profile agents`, both picked; comments shortened here, the full comments are in the code):
      ```yaml
      # masen profile agents
      #
      # Started from the built-in profiles Claude (Claude Code) and Codex (Codex CLI).
      # UNVERIFIED: Claude and Codex have not been tried under masen yet.
      # Check every line, start with --dry-run and read the summary.
      # Lines marked "adapt" depend on your installation (paths, versions):
      # change them to match your machine before the first run.
      #
      # Modes: hide, ro (the default), overlay (changes discarded at exit),
      # rw (changes reach the host), dev (device nodes only).
      mounts:
        # Claude (Claude Code)
        ~/.local/share/claude: ro          # the installed program; adapt
        ~/.local/bin/claude: ro            # its launcher; adapt
        ~/.claude/.credentials.json: rw    # credentials; rw keeps refreshes, overlay loses them
        # Codex (Codex CLI)
        ~/.nvm/versions/node/v24.0.0: ro   # Node.js and the npm prefix holding codex; adapt
        ~/.codex/auth.json: rw             # credentials; rw keeps refreshes, overlay loses them
      allow:
        # Claude (Claude Code)
        - api.anthropic.com                # model requests
        - platform.claude.com              # token exchange and refresh
        - claude.ai                        # account authentication
        # Codex (Codex CLI)
        - api.openai.com                   # API key login
        - chatgpt.com                      # model requests with a ChatGPT login
        - auth.openai.com                  # login, token refresh and revocation
      env:
        # Claude (Claude Code)
        - CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC   # optional: no updater, telemetry and the like
        # - CLAUDE_CODE_OAUTH_TOKEN                  # instead of the credentials file
        # - ANTHROPIC_API_KEY                        # or an API key
        # Codex (Codex CLI)
        # - OPENAI_API_KEY                           # instead of the credentials file
      ```
    - The saved file is an ordinary profile: nothing refers back to the starters, and a masen update never changes it.
- **Interfaces:**
  - `Load(home, name, physicalCwd string) (Result, error)`: `name` is the `--profile` value or empty for the default project profile. `Result` holds the `Profile` (`Mounts`, `Allow`, `Env`), the profile path (or the expected path) and `Found`, which is false only for a missing default profile.
  - `PhysicalCwd() (string, error)`, `Dir(home)`, `Path(home, name)`, `DefaultName(physicalCwd)`, `ValidMode(mode)`
  - `CheckOverlap(home, cwd string, rwPaths []string) error`, called by `hostrun` after `spec` has resolved the mounts
  - `Parse(data []byte) (Profile, error)`: the size limit, strict decoding and validation; what `Load` does after reading
  - `ReadForEdit(home, name, physicalCwd string) (Original, error)`: `Original` holds `Path`, `Exists`, the bytes, and the file's identity (device, inode) for `Save`
  - `Template(name, physicalCwd string) []byte`: `physicalCwd` is used only when `name` is empty
  - `Starters() []Starter` and `StarterText(name, physicalCwd string, picked []string) []byte` (see *Starting profiles*)
  - `Save(home string, orig Original, data []byte) error`: returns a `*Refusal` from the checks, a `*Conflict` (with `Path`) when the profile changed since `ReadForEdit`, or another error
  - refusals are `*Refusal` errors with `Path`, `Problem` and `Fix`
- **Profile schema:**
  ```yaml
  mounts:                 # path -> mode; mode is hide | ro | overlay | rw | dev (default ro if empty; dev for device nodes only)
    ~/go/pkg/mod: ro
    ~/.cache/go-build: overlay
    ~/.gitconfig: ro
    .env: hide            # relative paths are relative to the current folder
    /dev/ttyACM0: dev     # a device node; must exist when masen starts
  allow:                  # host names or IP literals, optional ":port"
    - proxy.golang.org
    - github.com
    - "github.com:22"
    - "[::1]:8080"
  env:                    # names of host variables to pass in (values are never stored)
    - GOFLAGS
    - GIT_AUTHOR_NAME
  ```
- **Depends on:** `go.yaml.in/yaml/v3`, `x/sys/unix`.

### `internal/spec` (resolving the sandbox spec; pure logic)
- **Responsibility:** turns the profile, the current folder and the host environment into a `Spec`. The `Spec` holds an ordered list of mounts, the environment and the allowlist.
- **Mounts:**
  - **Path resolution:**
    - `~` expands to `$HOME`, relative paths are resolved against the current folder, and paths are cleaned.
    - Every configured path must exist (checked with `Lstat`); a missing one is an error.
    - The source is the fully resolved path, as computed by masen's own resolver (below), not by `EvalSymlinks`. The destination is the configured absolute path, so a mounted symlink exposes its target at the symlink's location.
    - **Symlinks in writable places:**
      - **One resolver for the check and the source.** masen resolves each configured path itself, component by component, the way the kernel does, and records every symlink it meets on the way:
        - It `Lstat`s each component.
        - At a symlink, it reads the target. A relative target is resolved against the symlink's resolved parent folder; an absolute one starts again from `/`. The target's components are then resolved the same way, so links inside targets, chains of links, and intermediate folder links are all met and recorded.
        - After 40 symlinks it stops with a "too many levels of symbolic links" error, as the kernel does, so loops end. A missing component is the usual "does not exist" error.
        - The final resolved path is the mount's source, so the path that was checked is the path that is mounted.
      - Every recorded symlink is checked at its host location (its resolved parent folder plus its name). If that location is inside the current folder (configured and physical path, whatever the current folder's mode, `ro` and `overlay` included) or inside an `rw` mount (configured and resolved path), the entry is refused.
        - Example: `~/trusted-alias` → `project/planted` → `~/private`, with `~/trusted-alias: ro`, is refused because of `project/planted`, although the configured path lies outside the project.
      - The error names the configured entry, the offending symlink, its target, the writable folder, and the fix, for example `mount "~/trusted-alias": /home/u/project/planted (reached through /home/u/trusted-alias) is a symlink to /home/u/private inside the writable folder /home/u/project; remove the symlink or mount the target path directly`.
      - Reason: the agent can plant such a symlink during one run, for example by replacing `.git/hooks` with a symlink to `~/.ssh`. The next run would resolve it and mount the target, while the profile and the summary look unchanged.
      - Symlinks elsewhere keep working, for example `~/.gitconfig` pointing into a dotfiles repository. Symlinks inside `overlay` or `ro` mounts are not a concern, because the agent can't change them on the host.
      - The check applies to profile and `--mount` entries alike.
    - Two user entries (profile or `--mount`) with the same path after expanding `~`, resolving relative paths and cleaning are an error, for example `~/x` and `/home/u/x`, or `secrets` and `./secrets/`. Symlinks are not followed for this comparison. A symlink pointing into the current folder or an `rw` mount is refused by the symlink check anyway.
    - Sockets are detected for highlighting, and so are device nodes (see *Devices*).
    - **Devices (mode `dev`).** The type is decided from the `Lstat` of the resolved source (the final path from masen's resolver, so a symlink such as `/dev/serial/by-id/usb-...` → `/dev/ttyACM0` counts as the device it points to). A device node is anything with `fs.ModeDevice` set, character and block devices alike; block devices are allowed, as the vision says. The checks run in `Build`, so at run time and for `--dry-run`, after the path exists and the symlink check has passed, and before anything is opened:
      - `dev` on anything that isn't a device node (a folder such as `/dev/bus/usb`, a regular file, a socket, a FIFO) is refused: `mount "/dev/bus/usb": dev needs a device node, and this is a folder; add one entry per device, e.g. "/dev/bus/usb/001/004: dev"` (for a file or socket: "use ro, rw, overlay or hide"). So no single line grants every device below a folder.
      - `hide`, `ro`, `overlay` or `rw` on a device node is refused, with the fix naming `:dev`: `mount "/dev/ttyACM0": a character device can only be mounted with dev; write "/dev/ttyACM0: dev"`. Under those modes the node would be visible but unusable (bubblewrap mounts it `nodev`), and over a node the sandbox uses it would break it. This rule comes before the `overlay` type rule below, so a device always gets the `:dev` fix.
      - A missing device is the usual missing-path error; masen doesn't wait for a device and doesn't follow one that reappears under another name.
      - The mount gets the flag `Device` (with `Block` for block devices) for `summary`, which names the type. After these checks `Device` is true exactly when the mode is `dev`, so `bwrap` switches on the mode alone.
      - Devices found inside a mounted folder (for example under `/dev/bus/usb: ro`) are not entries of their own: they stay `nodev` and unusable, and masen doesn't refuse the folder for containing them.
      - masen adds no permission: the host's file mode and the user's groups (for example `dialout`, `kvm`), which the user namespace keeps, decide whether the device opens.
      - `spec.Check` can't know whether a path is a device, because it doesn't look at the host's files, so `--edit` saves `dev` entries without these checks; they apply at the next run, as the vision says.
    - **`overlay` needs a regular file or a folder.** An `overlay` entry whose resolved source is anything else (a FIFO or a socket; a device is refused by the rule above first) is refused, from the profile and from `--mount`, naming the path, its type, and the fix ("use ro, rw or hide"). Reason: a file `overlay` is fed to bubblewrap by masen reading the host file (`--bind-data`, see `internal/bwrap`). For a FIFO with no writer that read blocks forever (reproduced on 2026-12-09: `masen --dry-run --mount FIFO:overlay true` hangs), for a device it opens the device on the host, with whatever side effect that has, and for `/dev/zero` or `/dev/urandom` it would never end and fill memory. The check needs only the `Lstat` of the resolved source that `Build` already does, so it runs before anything is opened, also for `--dry-run`. `spec.Check` doesn't do it, because it doesn't look at the host's files.
  - **Defaults:**
    - `/usr` `ro` and `/etc` `ro`
    - `/bin`, `/sbin`, `/lib`, `/lib64`, `/lib32`, `/libx32`, each copied as it is on the host (a symlink is recreated as a symlink, a directory is mounted `ro`)
    - private `/tmp` and `/run` (in-memory), `/dev` minimal, `/proc` new
    - home as an empty, writable in-memory folder at `$HOME`. Internally it may be represented like a `hide` entry, but unlike a `hide` mount it is never made read-only, so programs can write to it during the run (for example ssh storing `~/.ssh/known_hosts`)
    - the current folder `rw`
    - the built-in hidden `/etc` list (see *Data*); entries missing on the host are skipped
    - the generated `/etc/ssh/ssh_config`, when the host has one
    - the masen binary itself, `ro` at `/run/masen/masen`
  - **Entries at a default path:** a profile or `--mount` entry whose destination is exactly a default path replaces that default for the run. The summary marks the entry as replaced.
    - Default paths that may be replaced are `$HOME`, the current folder, `/usr`, `/etc`, `/bin`, `/sbin`, `/lib`, `/lib64`, `/lib32`, `/libx32` and the entries of the built-in hidden `/etc` list. `/tmp`, `/run`, `/dev` and `/proc` can't be replaced (see *Refused mount paths*).
    - Examples:
      - `$HOME: ro` shows the real home folder read-only instead of the empty one.
      - `.: ro` or `.: overlay` keeps the agent from changing the current folder on the host.
      - `/etc/machine-id: ro` makes a hidden file visible again.
    - Checks tied to "the current folder" (profile-folder overlap, refused executables, symlink check) still apply when the current folder's mode is replaced. This keeps one rule independent of the mode.
  - **Refused mount paths:** a profile or `--mount` entry is refused, with the path and the reason named, when its destination is:
    - `/` itself (it would replace the whole sandbox view)
    - `/proc` or anything below it (the sandbox's own `/proc`)
    - `/dev` itself (the minimal `/dev`)
    - `/tmp` itself and `/run` itself (the private in-memory folders; mounting them would expose the host's whole `/tmp` or `/run` and their sockets)
    - `/run/masen` or anything below it (masen's own binary inside the sandbox)
    - `/etc/ssh/ssh_config` (the generated ssh configuration)
    - **the nodes of the sandbox's own `/dev`:** `/dev/null`, `/dev/zero`, `/dev/full`, `/dev/random`, `/dev/urandom`, `/dev/tty`, `/dev/console`, `/dev/core`, `/dev/fd`, `/dev/stdin`, `/dev/stdout`, `/dev/stderr`, `/dev/ptmx`, and `/dev/pts`, `/dev/shm` and `/dev/fd` with everything below them. masen doesn't create these itself: bubblewrap's `--dev` builds them (measured with bubblewrap 0.12.0; `/dev/console` appears only when a terminal is attached). Mounting over them would replace the sandbox's basics, for example a `/dev/null` that doesn't work or the host's `/dev/shm`.

    The check uses the cleaned, `~`-expanded destination. Other paths below `/dev`, `/run` and `/tmp` stay allowed, for example `/dev/kvm: dev`, `/dev/ttyACM0: dev` or an agent socket under `/run/user/`.

    **One list, checked against bubblewrap.** The `/dev` nodes are one exported constant, `spec.DevNodes` (with a flag for the entries whose subtree is refused too). The refusal check (in `Build` and in `Check`) reads only this list, and an end-to-end test lists the sandbox's `/dev` under the real bubblewrap, with and without a terminal, and fails if any entry is missing from `spec.DevNodes`. A bubblewrap version that adds a node therefore breaks the test instead of silently leaving the node unprotected. Names in the list that a given bubblewrap doesn't create cost nothing.
  - **Order:** mounts are sorted by path depth and then by path, so a parent is always mounted before its children and a nested mode overrides its parent's mode.
  - **Rename protection:** a folder that is a mount point can't be renamed (`EBUSY`). So for a nested mount, masen bind-mounts every intermediate folder onto itself, and the agent can't move the protected path, or a folder above it, out of the way and put its own content in its place.
    - **The parent is the nearest enclosing mount, whatever its mode.** For each mount, masen finds the deepest other folder mount that contains it (default, profile or command line, `ro` and `hide` included; self-binds don't count).
      - Only if that parent is `rw` or `overlay` does masen self-bind the folders between the parent and the mount.
      - If the nearest parent is `ro` or `hide` (including `.: ro`), there are no self-binds: nothing in it can be renamed.
      - A writable mount further up never counts. With `.` (`rw`), `a: ro` and `a/b/secret: hide`, the parent of `a/b/secret` is `a`, so `a/b` gets no self-bind. A writable self-bind of `a/b` would undo `a: ro`. Under `a: hide`, it would bring back the hidden siblings of `secret`.
    - Each self-bind takes its parent's mode and the source below the parent's source. Under an `rw` parent it is a writable bind of the host folder. Under an `overlay` parent it is an overlay with an in-memory upper layer, never a writable bind, which would make the host folder writable from the sandbox.
    - **Invariant:** at every path, a self-bind shows exactly what the sandbox would show there without it: same mode, same host content. It never shows hidden content and never grants host write access the effective parent doesn't grant. A unit test checks this for every self-bind in every test spec. Because of this, self-binds are left out of the summary, as now; the `--dry-run` command line still shows them.
    - The default empty home is a parent like any other and gets no self-binds (it is represented as `hide`). It is writable, but nothing in it reaches the host, so renames there change only the sandbox's own view.
- **Environment:**
  - **Passed from the host if set:** `TERM`, `COLORTERM`, `LANG`, `LANGUAGE`, `LC_*`, `TZ`, `PATH`, `USER`, `LOGNAME`, `SHELL`, `NO_COLOR`.
  - **Set by masen:**
    - `HOME`
    - `MASEN=1`
    - `HTTP_PROXY`, `HTTPS_PROXY`, `http_proxy`, `https_proxy` = `http://127.0.0.1:3128`
    - `NO_PROXY`, `no_proxy` = `localhost,127.0.0.1,::1`
    - `NODE_USE_ENV_PROXY=1`, so Node's built-in `fetch` uses the proxy
  - **From the profile:** the names listed under `env`.
    - An unset name is skipped and shown as unset in the summary.
    - Naming a variable that masen sets itself (any of those above) is a profile error.
- **Allowlist entries:**
  - `host` permits plain HTTP to port 80 and `CONNECT` to port 443.
  - `host:port` permits `CONNECT` to that port, and plain HTTP to that port.
  - Names are matched exactly and case-insensitively, with a trailing dot removed. There are no wildcards.
  - An IP literal matches only that address.
  - IPv6 literals must be written in brackets, with or without a port: `[::1]` or `[::1]:8080`. A bare IPv6 address such as `::1` is refused, because text like `::1:80` can't be told apart from an address with a port. `profile` validation and `spec` apply this same rule, so the error comes from the profile check with the profile's path.
- **Interfaces:**
  - `Build(in Input) (Spec, error)`. `Input` holds the profile's mounts (in file order), the `--mount` entries, the profile's `allow` and `env` lists, the physical current folder, the host environment and the host path of the masen executable. Profile and `--mount` entries are merged into one list before resolution, and each mount records its origin (default, profile or command line) for the summary.
  - `Spec` holds `Home`, the ordered `Mounts` (each with destination, resolved source, mode, origin and flags for folder, recreated symlink, socket, device and block device, replaced default, self-bind, built-in hide and generated content), the sorted `Env` with each variable's source, the `Unset` profile names, and the parsed `Allow` list.
  - `ParseMode` (`hide`, `ro`, `overlay`, `rw`, `dev`; `profile.ValidMode` and the `--mount` suffix accept the same five), `ParseAllow`, and `AllowList.Match(host, port)`, which `proxy` uses for its checks.
  - `DevNodes`, the list of the sandbox's own `/dev` nodes refused as destinations.
  - `Check(mounts []MountEntry, allow, envKeys []string, home string) error`: the checks of a profile that don't depend on the current folder or the host's files, used by `--edit` on save. It uses the same helpers as `Build`, so the rules exist once:
    - every mode parses, and `~user` is refused
    - absolute and `~` paths are expanded and cleaned, and refused mount paths (`/`, `/proc`, ..., the `DevNodes`) are refused, so `/dev/null: dev` fails at save time
    - duplicates: two absolute or `~` entries with the same expanded path (`~/x` and `/home/u/x`), or two relative entries with the same cleaned path (`secrets` and `./secrets/`). A relative entry is never compared with an absolute one, and never checked against the refused paths, because both depend on the current folder.
    - every `allow` entry parses with `ParseAllow`
    - every `env` name is valid and isn't a variable masen sets itself

    Not checked, because they depend on the current folder or the host: missing paths, symlinks, sockets, whether a path is a device node (the `dev` rules), the `overlay` type rule, the profile-folder overlap, refused current folders and executables. `Build` still runs every check at run time.
  - `MasenDest` (`/run/masen/masen`).
- **Depends on:** nothing outside the standard library. In particular, it doesn't import `profile`; `hostrun` maps the profile's data into `Input`.

### `internal/bwrap` (bubblewrap arguments)
- **Responsibility:** turns a `Spec` into a `bwrap` argument list and the extra file descriptors it needs. It also checks `bwrap --version` and whether the binary is setuid.
- **Fixed options:** `--unshare-all --die-with-parent --new-session --clearenv`, `--setenv` for every variable, and `--chdir <cwd>`. `--unshare-all` gives a network namespace containing only loopback, which bubblewrap brings up.
- **Mount modes:**

  | Mode | Folder | File |
  |---|---|---|
  | `ro` | `--ro-bind` | `--ro-bind` |
  | `rw` | `--bind` | `--bind` |
  | `overlay` | `--overlay-src SRC --tmp-overlay DEST` | `--bind-data FD`, fed from the open host file, so the copy is writable in memory (regular files only; `spec` refuses other types). The file is opened like a profile: `O_RDONLY\|O_NOFOLLOW\|O_NONBLOCK\|O_NOCTTY\|O_CLOEXEC`, then `fstat` must show a regular file, otherwise `Args` fails naming the path as "changed while being checked". So a source swapped for a FIFO, a device or a symlink after `spec`'s `Lstat` is never read or followed. |
  | `hide` | `--tmpfs`, made read-only afterwards | `--ro-bind-data FD` from an empty pipe |
  | `dev` | (refused by `spec`) | `--dev-bind SRC DEST`, for device nodes only; never followed by `--remount-ro`, which would add `nodev` |

  `--dev-bind` lifts `nodev` for that one node only; every other mount, including a folder that contains devices, stays `nodev` as bubblewrap makes it. A `dev` mount under a writable parent gets the usual rename-protection self-binds of the folders above it; the node itself is a file and gets none.

  The default home, `/tmp` and `/run` use `--tmpfs` and stay writable: the default home is never followed by `--remount-ro`, even if `spec` represents it like a `hide` entry. `/dev` uses `--dev`, `/proc` uses `--proc`.

  Rename-protection self-binds follow their parent's mode: `--bind SRC DEST` under the current folder or an `rw` parent, and `--overlay-src SRC --tmp-overlay DEST` under an `overlay` parent. A self-bind under an `overlay` parent is never a host `--bind`, because that would make the host folder writable from the sandbox. Self-binds under an `overlay` parent count as `overlay` use for the bubblewrap version and kernel checks.
- **Generated `ssh_config`:** fed through `--ro-bind-data` from a pipe: the masen block, then the host's `/etc/ssh/ssh_config` with its `Include` lines dropped (see `internal/connect`). The filter streams line by line and has no line-length limit.
- **Read-only remounts:** every `--remount-ro`, used for hidden folders, is emitted after all mounts and ordered deepest first. That way, nested mount points can still be created inside a hidden folder before it becomes read-only.
- **Command:** `/run/masen/masen __init -- <binary> [args...]`.
- **Descriptors in the sandbox:** fd 3 is the control channel (`ControlFD`, passed by `hostrun` as `ExtraFiles[0]`). The data descriptors returned by `Args` follow it: file `i` becomes fd `4+i`, so `hostrun` passes them as `ExtraFiles[1:]` in order. `sandboxinit` declares the same number 3 itself, because its production code doesn't import `bwrap`; a test inside `sandboxinit` (`internal/sandboxinit/controlfd_test.go`, package `sandboxinit`) imports `bwrap` and checks that its unexported `controlFD` equals `bwrap.ControlFD`.
- **Interfaces:**
  - `Args(s spec.Spec, cwd string, program []string) (argv []string, files []*os.File, err error)`: `argv` is without the `bwrap` word. The caller closes `files` after starting `bwrap`; on error no file stays open.
  - `Shell(argv) string`, which prints a shell-quoted command for `--dry-run`, with `<fd N>` placeholders for data descriptors
  - `Lookup() (string, error)`: the resolved path of `bwrap` on `PATH`, used for the run and for the refused-executable check
  - `NeedsOverlay(s spec.Spec) bool`: whether any mount, self-binds included, is a folder overlay
  - `CheckVersion(path string, needOverlay bool) error`: when overlay is needed, checks that the `bwrap` at `path` is 0.11.0 or newer and not setuid, and that the kernel is 5.11 or newer; otherwise it does nothing and executes nothing
- **Depends on:** `spec`.

### `internal/summary` (warning and summary)
- **Responsibility:**
  - Prints the vision's warning text verbatim, then the summary:
    - the profile path, or "none, defaults" with the expected path
    - each mount with its mode and origin, with `--mount` entries marked as from the command line: `rw`, `dev` and sockets highlighted, built-in hides listed compactly. A `dev` entry names its type (`character device` or `block device`), and when any `dev` entry is shown, one note follows the mounts: `dev: a mode does not limit a device; the program can read and write it as far as your permissions allow` (plus `a block device exposes the whole disk or partition` when one is a block device).
    - the allowed hosts and ports
    - the passed environment variable names, with names matching `*TOKEN*`, `*SECRET*`, `*PASSWORD*`, `*KEY*` or `*CREDENTIAL*` (case-insensitive) highlighted
  - After the run, prints the requests the proxy refused, with counts.
  - **Sandbox-originated strings:** strings that come from the sandbox, such as host names and ports in refused requests, are printed escaped. Control characters, escape sequences and non-printable bytes are shown as `\xNN` or `\u{...}`, so the sandbox can't send escape sequences to the host terminal. Paths and names from the profile are escaped the same way.
  - All output goes to stderr. ANSI colour is used only when stderr is a terminal and `NO_COLOR` is unset or empty; the escape codes are written by hand, with no colour library. The caller checks the terminal, so `summary` has no terminal code.
- **Interfaces:**
  - `Warning`, the warning text
  - `Print(w io.Writer, info Info, color bool)`: the warning and the summary. `Info` holds the profile path, whether it was found, and the `Spec`.
  - `PrintRefusals(w io.Writer, list []Refusal, others int, color bool)`: at most 100 entries, then the count of the rest; prints nothing when both are empty. `summary.Refusal` (`Method`, `Host`, `Port`, `Reason`, `Count`) is its own type, which `hostrun` fills from the proxy's records.
  - `UseColor(isTerminal bool, noColor string) bool`
  - `Escape(s string) string`
- **Depends on:** `spec`.

### `internal/control` (host and sandbox channel)
- **Responsibility:** a `SOCK_SEQPACKET` `socketpair`.
  - The host keeps one end with close-on-exec set.
  - The other end is passed to `bwrap` as an extra file descriptor, so it must stay open across the exec of `bwrap` and of `__init`. `__init` sets `FD_CLOEXEC` on it as its first step, so the program doesn't inherit it.

  Two messages:
  - **Sandbox to host, new connection:** for each new relay connection, `__init` creates a stream `socketpair` and sends one end with `SCM_RIGHTS`. The host serves it as one proxy client connection.
  - **Host to sandbox, signal:** the signal number, for `__init` to deliver to the program's process group.
  - **Sandbox to host, `started`:** sent once by `__init` when its own setup has succeeded, before it looks up and starts the program. The host uses it to tell setup failures from the program's exit codes.
- **Hardening of the host side.** The host treats everything on the channel as untrusted input:
  - It receives with `MSG_CMSG_CLOEXEC`.
  - It closes the channel on `MSG_CTRUNC`, on any message carrying anything other than exactly one file descriptor, and on unknown or malformed messages.
  - It checks every received descriptor with `fstat` (it must be a socket) and with `SO_DOMAIN` = `AF_UNIX` and `SO_TYPE` = `SOCK_STREAM`. A descriptor that fails is closed and counted as a refusal.
  - It allows at most 256 proxy connections at the same time (`MaxConns`) and refuses further ones until some close.
  - Refused descriptors and connections over the cap are counted, and the count is added to the refusal list after the run.
- **Wire format:** each message is exactly one packet. Byte 0 is the type: a new connection (1 byte, exactly one descriptor), `started` (1 byte, no descriptor), or a signal (5 bytes: the type and the signal number as 4 bytes big-endian, no descriptor). A wrong length, an unknown type, a type sent in the wrong direction or a wrong number of descriptors is malformed.
- **Hardening of `__init`:** it sets `PR_SET_DUMPABLE` to 0, so the program, which runs as the same user, can't attach to it with `ptrace` or read its memory. A process that took over `__init` anyway would gain only what the relay already offers.
- **Interfaces:**
  - `Pair() (host, sandbox *os.File, err error)`: both ends start close-on-exec. The sandbox end becomes inheritable when passed through `exec.Cmd.ExtraFiles`.
  - `SetCloexec(fd int) error`
  - Host side: `NewListener(f *os.File) (*Listener, error)` takes ownership of the host end. `*Listener` is a `net.Listener` (`Accept`, `Close`, `Addr`) that yields the received connections, plus:
    - `SendSignal(sig)`
    - `Started() <-chan struct{}`, closed when `started` arrives
    - `Done() <-chan struct{}`, closed when the channel has closed for any reason
    - `Refused() int`, the refused-descriptor count
  - Sandbox side: `NewSandbox(f *os.File)` and `NewSandboxFD(fd int)` return a `*Sandbox` with `SendConn() (net.Conn, error)`, `SendStarted()`, `RecvSignal()` and `Close()`.
  - **Ordering contract:** the listener closes `Started()` from its own reading goroutine, so it can lag `bwrap`'s exit. A caller that needs to know whether `started` arrived reads `Started()` only after `Done()` has closed, never right after `bwrap` exits.
- **Depends on:** `x/sys/unix`.

### `internal/proxy` (host-side filtering proxy)
- **Responsibility:** an HTTP/1.1 proxy (`net/http.Server`) running on the `control` listener.
  - **Order of checks:** the allowlist is checked first. A name that isn't on the allowlist is never resolved, so the proxy can't be used to send DNS queries, and DNS tunnelling stays impossible.
  - **`CONNECT host:port`:**
    - Checks the allowlist.
    - Resolves the name on the host and drops refused addresses.
    - Dials the checked IP (never the name again, so rebinding has no second chance), with a 10-second dial timeout.
    - Answers `200` and copies bytes both ways.
  - **Plain HTTP (absolute-form `http://` URL):**
    - Checks the allowlist for the URL's host and port. Go's server takes the request's host from the absolute URL.
    - Forwards the request with `httputil.ReverseProxy` and a `Rewrite` function that always sets the outgoing `Host` to the checked host and port. A `Host` header from the client never reaches the server, so the request can only address the checked site, not another site on the same IP.
    - The transport dials only the checked IP and never uses a proxy itself. It removes hop-by-hop and `Proxy-*` headers and streams without buffering (`FlushInterval: -1`).
  - **Address filter:** an address in one of the ranges below is refused, unless the allowlist entry that matched is an IP literal equal to that address (compared in canonical form). A host-name entry never lifts the filter, even a name such as `localhost` or one that only resolves internally: names are always resolved and filtered, which is what stops DNS rebinding. To reach a local or internal service, allow its address, for example `127.0.0.1:8080` or `[::1]:8080`. Teredo is refused even when named. An IPv6 address that embeds an IPv4 address at a fixed place (IPv4-mapped, well-known NAT64 `64:ff9b::/96`, 6to4) is refused if the embedded IPv4 address is refused. Local-use NAT64 (`64:ff9b:1::/48`) is refused as a whole, because its encoding isn't fixed. NAT64 prefixes that a network operator picks itself can't be recognised at all; the vision lists this under *What masen v1 does not protect* (the name must still be allowlisted).

    | Range | Meaning |
    |---|---|
    | `0.0.0.0/8`, `::/128` | Unspecified, "this network" |
    | `127.0.0.0/8`, `::1/128` | Loopback |
    | `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16` | Private (RFC 1918) |
    | `100.64.0.0/10` | Shared address space (carrier-grade NAT) |
    | `169.254.0.0/16`, `fe80::/10` | Link-local, including cloud metadata `169.254.169.254` |
    | `192.0.0.0/24` | IETF protocol assignments |
    | `192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`, `2001:db8::/32` | Documentation |
    | `198.18.0.0/15` | Benchmarking |
    | `224.0.0.0/4`, `ff00::/8` | Multicast |
    | `240.0.0.0/4`, `255.255.255.255/32` | Reserved, broadcast |
    | `fc00::/7`, `fec0::/10` | Unique local, deprecated site-local |
    | `100::/64` | Discard-only |
    | `2001::/32` | Teredo (refused entirely) |
    | `::ffff:0:0/96` | IPv4-mapped: the embedded IPv4 address is checked |
    | `64:ff9b::/96` | Well-known NAT64 prefix (RFC 6052): always the /96 encoding, so the embedded IPv4 address (the last four bytes) is checked |
    | `64:ff9b:1::/48` | Local-use NAT64 (RFC 8215): refused entirely, except for an equal IP-literal entry. The local network picks the encoding (prefix length /48 to /96), so the embedded IPv4 address can't be read reliably. `64:ff9b:1:7f00:0:100:808:808` holds `8.8.8.8` read as /96, but `127.0.0.1` read as /48. |
    | `2002::/16` | 6to4: the embedded IPv4 address is checked |
  - **Refusals:** any other method or scheme, or a refused host, address or port, gets `403` with a one-line plain-text reason. The refusal is recorded for the summary after the run, with at most 100 distinct entries plus a count of the rest. Nothing is printed during the run, so an agent TUI isn't garbled.
  - **Upstream failures:** a name that fails to resolve, a dial that fails, or a failed upstream request gets `502` with a one-line reason. These are not refusals and are not recorded, because the request was permitted.
- **Interfaces:**
  - `New(allow spec.AllowList, r Resolver) *Proxy`. `Resolver` has `LookupNetIP(ctx, network, host)`; `*net.Resolver` satisfies it, and tests inject their own.
  - `Serve(l net.Listener) error` serves until `Close`, then returns `http.ErrServerClosed`, which is not an error.
  - `Close() error` stops serving and also closes open `CONNECT` tunnels.
  - `Refused() (list []Refusal, others int)`: at most 100 distinct refusals (`Method`, `Host`, `Port`, `Reason`, `Count`) and the number beyond them. Read it after `Close`.
- **Depends on:** `spec` (allowlist types). It takes any `net.Listener`; `hostrun` passes the `control` listener, so `proxy` doesn't import `control`.

### `internal/term` (pseudo-terminal relay, host side)
- **Responsibility:** no host terminal file descriptor ever enters the sandbox.
  - If any of stdin, stdout or stderr is a terminal, masen opens a new pseudo-terminal (`/dev/ptmx` via `x/sys/unix`) and replaces every terminal descriptor with the pseudo-terminal's slave side. Non-terminal descriptors (pipes, files) pass through unchanged.
  - If stdin is a terminal, it is put in raw mode with `x/term`.
  - masen copies bytes between the host terminal and the master side, copies the window size at start, and copies it again on every `SIGWINCH` (`TIOCSWINSZ`).
  - **At the end of a run:**
    - masen stops copying, waits briefly (about 100 ms) for late terminal replies, then discards pending host terminal input (`tcflush(TCIFLUSH)`).
    - **Stopping never waits on a blocked write.** If the program stopped reading, the pseudo-terminal's input queue is full and the input copier is blocked writing to the master. `Stop` therefore signals the stop pipe and then sets a write deadline in the past on the master (`SetWriteDeadline(time.Now())`; the master is non-blocking and in Go's poller, so a pending `Write` returns at once). Only then does it wait for the input copier. The copier treats the deadline error as the end. Input that couldn't be delivered is dropped, as the flush would drop it anyway. Output draining keeps its own read deadline, and the flush, the terminal restore and the idempotent cleanup stay unchanged. Every other wait in `Stop` is bounded too.
    - It then restores the terminal state.
    - This drops answers the host terminal sent to escape-sequence queries from the sandbox, and anything typed ahead, so none of it reaches the host shell as input.
  - The terminal state is restored on every exit path, including panics and fatal signals.
- **Interfaces:**
  - `Start(stdin, stdout, stderr *os.File) (*Relay, error)`: never reads `os.Stdin` and friends itself. If none of them is a terminal, the relay does nothing and hands the originals back.
  - `Stdin()`, `Stdout()`, `Stderr()`: the descriptors to give the sandbox
  - `Stop()`: after the program has exited; stops copying, waits, flushes and restores
  - `Restore()`: idempotent, safe from any goroutine, including a signal handler
- **Depends on:** `x/term`, `x/sys/unix`.

### `internal/menu` (checkbox menu on the host terminal, for `--edit`)
A package of its own rather than part of `term` (which relays a terminal into the sandbox and shares with the menu only `x/term` raw mode and, in tests, `term.OpenPTY`) or `hostrun` (so the key decoder and the drawing can be tested alone). It knows nothing about profiles: it shows rows and returns the selected indexes.
- **Responsibility:**
  - **What it shows,** on the given output (stderr), one write per redraw:
    ```
    masen: new profile /home/you/.config/masen/agents.yaml
    Start from (arrows move, Space selects, Enter confirms, Esc cancels):
    > [ ] Claude   Claude Code (unverified)
      [ ] Codex    Codex CLI (unverified)
    ```
    The caller passes the title line and the row texts (already escaped with `summary.Escape`). `>` marks the cursor row and `[x]` a selected row. When colour is on, the cursor row is also shown in reverse video (`ESC[7m`); with `NO_COLOR` set or colour off, the `>` and `[x]` markers alone carry the state. Cursor movement and line erasing (`\r`, `ESC[nA`, `ESC[K`) are not colour and are always used; masen relies on this VT100 subset, which every terminal emulator in use understands, and reads no terminfo.
  - **Redraw:** after every key, the cursor goes back up to the first menu line and every line is rewritten and erased to its end. Before each redraw the window width is read again (`x/term.GetSize` on the output; 80 if it fails), and every line is cut to width − 1 columns. Columns are counted without a width table: a printable ASCII character counts 1, every other rune counts 2. This overestimates narrow non-ASCII characters (a line may be cut a little early) but never underestimates wide ones (CJK, emoji, for example in a home folder path in the title), so no line wraps and the cursor-up count stays right, also after a resize. There is no `SIGWINCH` handler: the next key redraws at the new width. A window with fewer rows than the menu (two plus the number of rows, four in v1) isn't handled specially; the drawing may scroll and look garbled there, but keys still work and the result is right.
  - **At the end** (any outcome), the menu lines are erased and the cursor is left at the start of the first one. The menu prints nothing else: the caller prints what follows (`hostrun` prints `masen: starting from Claude, Codex` from the starters' names, `masen: starting from the empty template`, or its cancel or signal message). So the menu needs no rule for getting a name out of a row text.
  - **Raw mode:** `x/term.MakeRaw` on the input descriptor (stdin). In raw mode `ISIG` and `ICANON` are off, so Ctrl-C (0x03), Ctrl-\ (0x1c) and Ctrl-Z (0x1a) arrive as bytes and no signal is generated by the keyboard; echo is off.
  - **Restoring the terminal on every exit path:** `Run` restores the saved state (`x/term.Restore`) with a `defer`, so it is restored on return and on a panic. Signals don't kill masen during the menu, because `hostrun` has caught the four signals before calling `Run` and passes the signal channel in; a signal makes `Run` return through the same `defer`. Before restoring, pending input is discarded (`TCIFLUSH`), so keys typed ahead after Enter don't reach the editor as commands. Only `SIGKILL` (and a `SIGSTOP`/`SIGTSTP` from outside, after which the shell takes the terminal back) can leave the terminal raw; `reset` fixes it. This is stated in the README.
  - **Reading without a stray reader:** the input is read only by `Run`'s own loop, never by a background goroutine, because a goroutine still blocked in `read` after the menu returned would swallow the editor's first keystroke. The loop waits with `unix.Poll` on two descriptors: the input, and the read end of a private pipe. A small goroutine waits on the signal channel and writes one byte to the pipe; `Run` then returns `Result{Signal: s}`. The pipe and the goroutine are closed and ended before `Run` returns.
  - **Key decoding** (`decode.go`, a pure state machine, no I/O):

    | Input | Key |
    |---|---|
    | `ESC [ A`, `ESC O A` | Up |
    | `ESC [ B`, `ESC O B` | Down |
    | `0x20` | Space: toggle the cursor row |
    | `0x0d`, `0x0a` | Enter: confirm |
    | `ESC` with no further byte within 100 ms | Esc: cancel |
    | `0x03` (Ctrl-C), `0x1c` (Ctrl-\), `0x04` (Ctrl-D) | cancel |
    | end of input (`read` returns 0, or `POLLHUP`) | cancel |
    | any other `ESC [` or `ESC O` sequence (Home, function keys, `ESC [ 1 ; 5 A`, ...) | read to its final byte (`0x40`–`0x7e`) and ignored |
    | any other byte | ignored |

    **Control bytes always count.** A control byte (`0x00`–`0x1f`, including `ESC`) is never part of a sequence. When one arrives in the middle of an `ESC` or `ESC [`/`ESC O` sequence (for example after Alt+[ sends `ESC [`), the pending sequence is dropped and the byte is decoded again from the ground state. So Enter, Ctrl-C, Ctrl-\, Ctrl-D and Esc always confirm or cancel, and an arrow key typed after a stray prefix still moves. `ESC` followed by a printable byte other than `[` or `O` (Alt plus a key) stays ignored as a pair.

    The lone-Esc rule: after an `ESC` byte, the loop polls the input with a 100 ms timeout. If a byte arrives, it continues the sequence; if not, the decoder gets a `Timeout` event and reports Esc. 100 ms covers an arrow key whose bytes arrive split (over ssh, for example), as ncurses and vim's `ttimeoutlen` do, and a lone Esc costs only that delay. The decoder's interface is `Feed(b byte) (Key, bool)` plus `Timeout() (Key, bool)`, so the unit tests feed bytes and timeouts in any order, with no clock.
  - Up on the first row and Down on the last row stay put (no wrap-around).
- **Interfaces:**
  - `Run(in, out *os.File, title string, rows []string, color bool, signals <-chan os.Signal) (Result, error)`. `Result` holds `Selected []int` (in row order), `Cancelled bool` and `Signal os.Signal`. An error means the terminal failed (raw mode, poll or read error other than end of input); the terminal is restored on that path too.
  - `Decoder` with `Feed` and `Timeout`, and the `Key` constants.
- **Depends on:** `x/term`, `x/sys/unix`.

### `internal/sandboxinit` (`__init`, inside the sandbox)
- **Responsibility:**
  - Sets `FD_CLOEXEC` on the control descriptor (fd 3) and on every inherited descriptor above it, so the program gets only 0, 1 and 2, and sets `PR_SET_DUMPABLE` to 0.
  - If it was given a pseudo-terminal slave, makes it the controlling terminal: it first calls `setsid` (unless it already leads its session), then `TIOCSCTTY`. bubblewrap's `--new-session` calls `setsid` in bubblewrap's own process before it forks, so `__init` starts inside bubblewrap's session without leading it, and `TIOCSCTTY` would fail with `EPERM`. The new session has no controlling terminal until `TIOCSCTTY` gives it the pseudo-terminal, so the host terminal never comes in. A failure of `setsid` or `TIOCSCTTY` is a setup failure: exit 125, without `started`.
  - Listens on `127.0.0.1:3128` and hands each accepted connection to the host through `control`.
  - Finds `<binary>` on the sandbox's `PATH` and starts it in its own process group, as the terminal's foreground group when there is a terminal.
  - Sends `started` over `control` once its own setup (terminal, relay) has succeeded, before it looks up and starts the program. If its setup fails, it exits without sending it. A program that isn't found or can't be executed is reported after `started`, as 127 or 126.
  - Delivers signals received from the host.
  - Exits with the program's exit code: 128+N for signal N, 127 if not found, 126 if not executable.
  - If the control channel closes, kills the program.
- **Interfaces:**
  - `Main(args []string) int`
  - `Relay(l net.Listener, sb *control.Sandbox) error`: accepts connections on `l` and hands each one to the host through `sb.SendConn`, copying both ways with half-close. It returns nil when `l` is closed. Exported so integration tests can run the relay on any loopback port without bubblewrap.
- **Depends on:** `control`, `x/sys/unix`. Its tests also import `bwrap`, only to check `ControlFD` (test-only import; see *Descriptors in the sandbox* under `internal/bwrap`).

### `internal/connect` (`__connect`, inside the sandbox)
- **Responsibility:** connects to `127.0.0.1:3128`, sends `CONNECT HOST:PORT HTTP/1.1`, and checks for `200`. It then copies stdin and stdout to and from the tunnel. On a refusal it prints the proxy's reason to stderr and exits 1.
- **Used by:** the generated `/etc/ssh/ssh_config`, which is the host's `/etc/ssh/ssh_config` with this block at the top:
  ```
  Host *
      ProxyCommand /run/masen/masen __connect %h %p
  ```
  It reaches ssh, scp, rsync and git over SSH. A `ProxyCommand` or `ProxyJump` in a `~/.ssh/config` the user mounts takes precedence.
- **`Include` lines are dropped.** `bwrap` copies the host's file line by line and replaces every `Include` directive with the comment `# masen: dropped: <original line>`. A line is an `Include` directive when its first word, compared case-insensitively, is `include`, followed by whitespace or `=`. Leading whitespace is allowed, and lines inside `Host` or `Match` blocks count too.
  - **Why:** OpenSSH checks the owner of every file it reads through `Include` (it must be root or the user). In the sandbox's user namespace, root-owned host files show up as owned by `nobody`, so ssh stops with "Bad owner or permissions" before it connects. Stock Debian and Ubuntu include `/etc/ssh/ssh_config.d/*.conf`, so without this ssh fails there.
  - **What is lost:** settings from the host's drop-in files. Typical examples are systemd's `unix/*` and `vsock/*` proxies, which can't work in the sandbox and would be shadowed by masen's `Host *` block anyway, and Fedora's crypto policy, which falls back to OpenSSH's defaults. Settings written directly in `/etc/ssh/ssh_config` are kept. Users who need a drop-in setting put it in a `~/.ssh/config` they mount.
  - **Same problem in the user's config:** an `Include` of a root-owned file in a mounted `~/.ssh/config` fails the same way. masen doesn't change files the user mounts, so the user documentation must say this.
- **Host keys (`known_hosts`):** masen provides none and doesn't change ssh's host-key settings.
  - ssh reads `/etc/ssh/ssh_known_hosts` (part of the read-only `/etc`, if the host has it) and `~/.ssh/known_hosts`.
  - `~/.ssh/known_hosts` exists only if the user mounts it or `~/.ssh`. Mounted `ro`, ssh verifies known hosts and only warns that it can't add new ones.
  - Without either, ssh asks for confirmation through the pseudo-terminal (`StrictHostKeyChecking ask`). The answer is stored in the in-memory home and lost after the run.
  - Without a terminal, the connection fails, which is safe.
  - The user documentation must explain this.
- **Interfaces:** `Main(args []string) int`, where `args` is the full `os.Args` (`args[2]` the host, `args[3]` the port).
- **Depends on:** the standard library only.

## Data
- **Profiles:** `~/.config/masen/NAME.yaml` and `~/.config/masen/project-<hash>.yaml`.
  - The user writes and owns them. A run only reads them and never creates, changes or mounts them. Only `masen --edit` writes them, on the user's valid save: a new profile as 0600, missing folders up to `~/.config/masen/` as 0700, an existing profile replaced with its permissions kept.
  - They hold mounts, the allowlist and environment variable names, never secrets or values.
  - They aren't shared or versioned with any project.
- **Built-in hidden `/etc` list** (compiled in; each entry is hidden only if it exists on the host):
  - `/etc/environment`, `/etc/environment.d/`
  - `/etc/machine-id`, `/etc/hostid`
  - `/etc/fstab`, `/etc/crypttab`
  - `/etc/subuid`, `/etc/subgid`
  - `/etc/ssh/ssh_host_*_key` (private host keys, as defence in depth)
  - `/etc/NetworkManager/system-connections/`, `/etc/wpa_supplicant/`
- **Built-in starting profiles** (compiled in, `internal/profile/starter.go`): `Claude` and `Codex`, as Go data. They are copied once into the editing copy of a new profile and are never read at run time. Their content must match the README's *Running coding agents* examples; a unit test enforces it (see *Testing scopes*).
- **In memory, for one run only:**
  - the home folder, `/tmp`, `/run`, `overlay` layers and copies, and hidden placeholders (all bubblewrap tmpfs)
  - the generated `ssh_config`
  - the proxy's refusal list

  All of it is discarded when the run ends.
- **The current folder and `rw` mounts:** the user's host data, changed directly by the sandboxed program.
- **The editing copy of `--edit`:** a 0600 file in a private 0700 folder under `$TMPDIR` (or `/tmp`), removed when masen exits. It stays only after a save conflict, so the user can merge it, and after a `SIGKILL`.
- **Nothing else:** masen writes no state, cache, log or socket file anywhere on the host.

## Integrations
- **bubblewrap:**
  - executed from the host `PATH`
  - version checked only when `overlay` is used: it must be 0.11.0 or newer and not setuid
  - kernel 5.11 or newer is needed for `overlay`, and unprivileged user namespaces are needed always
  - masen reports bubblewrap's error output unchanged when the sandbox can't be created
- **Host name resolution:** Go's pure-Go resolver on the host side, reading `/etc/resolv.conf` and `/etc/hosts`. Only allowlisted names are resolved. The sandbox itself has no DNS.
- **Network clients inside the sandbox:**
  - Clients that honour proxy variables reach the network through the relay.
    - **Verified by end-to-end tests:** curl, git over HTTPS.
    - **Expected to work from their documentation, but not yet verified:** pip, npm, go, Node `fetch` with `NODE_USE_ENV_PROXY=1` (honoured from Node 24.0.0 and 22.21.0, per the Node CLI reference; older Node ignores it), Claude Code, Codex. See *Open questions*.
  - **Claude Code and Codex through the proxy** (checked on 2026-12-09 against Claude Code's documentation and Codex's source; nothing of it has been run under masen):
    - **What fits masen's proxy, from the sources:** both read the proxy variables masen sets. masen's value `http://127.0.0.1:3128` is a complete URL, as both expect. Both talk HTTPS (and WebSocket over TLS) to port 443, which reaches the proxy as `CONNECT host:443`, so a plain `host` allowlist entry is enough, and TLS stays end to end, so no CA setup is needed. Neither needs SOCKS (Claude Code doesn't support it).
    - **Claude Code** ([network configuration](https://code.claude.com/docs/en/network-config), [authentication](https://code.claude.com/docs/en/authentication)): uses the first of `https_proxy`, `HTTPS_PROXY`, `http_proxy`, `HTTP_PROXY`, and accepts a comma-separated `NO_PROXY`. Its WebSocket connections to loopback never use the proxy. Required hosts for a claude.ai or Console login: `api.anthropic.com` (model requests, also feature flags and telemetry), `platform.claude.com` (OAuth token exchange and refresh, also for claude.ai accounts), `claude.ai` (account authentication). Everything else in its list is optional for the CLI (updater, plugins, MCP connectors, telemetry, changelog); `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC` turns off the non-essential traffic. Credentials are in `~/.claude/.credentials.json` (0600) on Linux, or come from `CLAUDE_CODE_OAUTH_TOKEN` (a one-year token from `claude setup-token`) or `ANTHROPIC_API_KEY`.
    - **Codex** (source of `openai/codex` at e8bc202, 2026-12-09): its HTTP client (`codex-rs/http-client/src/outbound_proxy.rs`) takes `HTTPS_PROXY` (or `https_proxy`, then `ALL_PROXY`) for `https` URLs, `HTTPS_PROXY`, then `HTTP_PROXY`, then `ALL_PROXY` for `wss` URLs, and honours `NO_PROXY`. On Linux the system-proxy lookup always reports "unavailable", so these variables decide. Hosts in the source: `api.openai.com` (API key login), `chatgpt.com` (model requests with a ChatGPT login, `https://chatgpt.com/backend-api/codex`), `auth.openai.com` (login, token refresh and revocation). Credentials are in `~/.codex/auth.json` (under `CODEX_HOME`) by default; headless login is `codex login --device-auth` or a copied `auth.json`.
    - **Consequences for the README examples:**
      - A token refresh rewrites the credentials file, so the credentials must be mounted `rw` (persisting refreshes, and exposing the file to the agent, which the README must say), or `overlay` (refreshes lost after the run). An environment token (`CLAUDE_CODE_OAUTH_TOKEN`, `ANTHROPIC_API_KEY`, `OPENAI_API_KEY`) through `env` avoids the file and is shown highlighted in the summary.
      - Browser logins inside the sandbox redirect to a callback on the sandbox's loopback (Codex port 1455), which the host browser can't reach. The README tells users to log in on the host first, or use a device-code or pasted-code flow.
      - The installed program must be mounted (for example `~/.local/share/claude` and `~/.local/bin/claude`, or the npm prefix and the Node.js it needs).
    - **Not verified, and not claimed:** that either agent works end to end under masen; that every code path (MCP servers, web search, plugin and update checks, the Codex responses WebSocket) uses the proxy variables; that the browser and pasted-code login flows work in the sandbox; that Codex's own Linux sandbox can start inside masen's (it needs namespaces or Landlock inside bubblewrap's user namespace); which files besides the credentials each agent needs (for example `~/.claude.json`) and whether `overlay` or `ro` suffices for them.
    - **The built-in starting profiles** `Claude` and `Codex` (see `internal/profile`) carry the same entries as the README examples, so everything above, verified or not, applies to them too; they stay marked unverified until the manual run is recorded.
  - Every OpenSSH-based tool reaches the network through the generated `ssh_config`.
  - Other clients don't reach the network at all (a known limitation from the vision).
- **The terminal:** through the pseudo-terminal relay. `--edit` also uses the host terminal directly, for the starting-profile menu and for the editor.
- **Device nodes** (checked on 2026-12-09 on the development machine: Debian 13 arm64, Linux 6.18, bubblewrap 0.12.0, user in the `gpio` group; in a scratch folder, nothing in the repository touched):
  - bubblewrap's `--bind` and `--ro-bind` always mount with `nodev`, and only `--dev-bind` doesn't. `/proc/self/mountinfo` inside the sandbox shows `rw,nosuid,nodev` for `--bind`, `ro,nosuid,nodev` for `--ro-bind`, and `rw,nosuid` for `--dev-bind`.
  - Opening a device node on a `nodev` mount fails with `EACCES`, for reading as well as writing. Checked with `/dev/gpiochip0` (group `gpio`, the user a member), `/dev/fuse` and `/dev/net/tun` (both 0666): each opens for reading and writing with `--dev-bind`, and fails with "Permission denied" with `--bind` and `--ro-bind`. A `--dev-bind` to a path outside `/dev` works too. The user's supplementary groups still count in the user namespace.
  - Through masen before the `dev` mode (`masen --mount /dev/fuse:ro`, `:rw`, `/dev/gpiochip0:rw`): the node is visible with its type and permissions, and every open fails with "Permission denied". `--mount /dev/null:ro` lays a `nodev` `/dev/null` over the working one from `--dev`, so `/dev/null` stops working in that sandbox. `hide` on a device gives an empty regular file. `overlay` on a device opened the device on the host, even for `--dry-run`. These are the reasons `spec` refuses the other modes on device nodes and refuses the sandbox's own `/dev` nodes as destinations.
  - bubblewrap's `--remount-ro` also sets `nodev`, so a read-only device mount isn't possible with bubblewrap. It wouldn't limit anything anyway: the kernel ignores a read-only mount when a device node is opened for writing (checked with `unshare -rm`: `/dev/fuse` bind-mounted and remounted `ro,nosuid` without `nodev` still opens for reading and writing), so a mode can't limit a device, just as it can't limit a socket.
  - **Consequence for masen:** a device is usable only through the mode `dev`, which `bwrap` emits as `--dev-bind` (see `internal/spec` and `internal/bwrap`); the other modes are refused on device nodes. The user's own permissions still decide: the user namespace keeps the user's supplementary groups, and masen adds none. A device must exist when masen starts; one plugged in later, or one that reappears under another name (a board re-enumerating while being flashed), isn't in the sandbox. Not checked on the development machine: `/dev/kvm` (the user isn't in the `kvm` group) and block devices (`/dev/loop0` belongs to `disk`); the kernel rule is the same for them.
- **GitHub Actions:** CI only. A workflow (`.github/workflows/ci.yml`) runs on every push and pull request with two jobs:
  - **`check`:** lint, `govulncheck`, unit and integration tests, the race scope, and both cross-builds.
  - **`e2e`:**
    - installs `bubblewrap`, `curl`, `git` and `openssh-client` with `apt`
    - lifts Ubuntu's AppArmor restriction on unprivileged user namespaces (`sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0`)
    - prints `sysctl dev.tty.legacy_tiocsti` and `bwrap --version` (step `Kernel and bubblewrap`; diagnostic only, no test depends on it)
    - runs the end-to-end tests

    Ubuntu's bubblewrap is older than 0.11.0, so the `overlay` tests skip there with an explicit message (`t.Skip`). They run locally on Debian 13 (bubblewrap 0.12.0).

## Runtime and deployment
- **Local build:** `go build -trimpath -o masen ./cmd/masen` (with `CGO_ENABLED=0`).
- **Release builds:** `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o dist/masen-linux-amd64 ./cmd/masen`, and the same with `GOARCH=arm64`.
- **Install:** copy the binary onto `PATH`, for example `~/.local/bin/masen`. It is never setuid, and it must not live inside a project folder or an `rw` mount; masen refuses that.
- **Runtime requirements:** Linux with unprivileged user namespaces, and `bwrap` on `PATH` (0.11.0 or newer and Linux 5.11 or newer for `overlay`).
- **Processes during a run:**
  - `masen` (host) is the parent of `bwrap`, which runs in its own process group. `bwrap` runs `/run/masen/masen __init` as its child in the new namespaces, and `__init` is the parent of the program.
  - Sessions inside the sandbox with a terminal (measured with bubblewrap 0.12.0): `bwrap` is pid 1 and leads its own session, with no controlling terminal; `__init` is pid 2 and leads a second session, with the pseudo-terminal as its controlling terminal; the program runs in that session in its own process group, which is the terminal's foreground group.
  - The proxy, the pseudo-terminal relay and signal forwarding are goroutines in the host `masen` process.
  - The sandbox ends with masen (`--die-with-parent`, and `__init` kills the program when the control channel closes).
- **User documentation:** `README.md`. It must cover:
  - the warning from the vision, stated prominently
  - the story of the name, opening with Lucknor's epigraph
  - profile format and location, including the required permissions and the `chmod` fixes
  - a *Usage* section: running a program under a profile; `--mount`, `--profile` and `--dry-run`; editing a profile with `masen --edit` and `masen --edit --profile NAME` (editor choice, `$VISUAL`/`$EDITOR` split on white space with no shell, the template, the reopen offer, exit codes); the starting-profile menu for a new profile (keys, shown only when stdin and stderr are terminals, otherwise the empty template, the merged text, the unverified and "adapt" marks, `save it unchanged? [y/N]`, cancel with exit 125, and `reset` if a `SIGKILL` left the terminal raw); and real examples running `claude` and `codex`, with the mounts and allowlist each needs, built from *Network clients inside the sandbox* under *Integrations*. The examples must say which parts are checked only against the agents' documentation and source, until they are verified (see *Open questions*), and that the built-in `Claude` and `Codex` starting profiles hold the same entries.
  - that `overlay` is refused for anything but regular files and folders
  - devices: the mode `dev` (profile and `--mount PATH:dev`), one entry per device node; `dev` refused on folders, files and sockets, and the other modes refused on device nodes with the fix `:dev`; the refused `/dev` nodes of the sandbox (the full `spec.DevNodes` list); that a mode doesn't limit a device and a block device exposes the whole disk or partition; that the device must exist when masen starts and a re-enumerated device isn't followed; that the host permissions and groups (for example `dialout`, `kvm`) still decide, and masen adds none; that a device inside a mounted folder stays unusable; and how the summary shows `dev` entries
  - how ssh finds host keys (`known_hosts`)
  - that the host's ssh `Include` drop-ins are not used in the sandbox, and that an `Include` of a root-owned file in a mounted `~/.ssh/config` makes ssh fail
  - the threat model and known limitations, including terminal escape sequences and the advice to disable OSC 52 in the terminal
  - that a host-name allow entry never permits an internal address, not even `localhost`; only an equal IP-literal entry does. That local-use NAT64 addresses (`64:ff9b:1::/48`) are refused for host-name entries. That a NAT64 prefix chosen by the network can't be recognised.
  - installing masen outside any project folder
- **Development machine:** Debian 13 arm64 with `apt install golang-go bubblewrap` (Go 1.24, bubblewrap 0.12.0).

## Testing scopes
| Scope | What it covers | Command |
|---|---|---|
| Lint | Formatting and vet checks. Must produce no output and no errors. Runs locally and in CI. | `test -z "$(gofmt -l .)" && go vet ./... && go vet -tags integration ./... && go vet -tags e2e ./...` |
| Vulnerabilities | Known vulnerabilities in masen's code paths, its modules and the Go standard library. Runs locally and in CI. | `go run golang.org/x/vuln/cmd/govulncheck@latest ./...` |
| Unit | Pure logic, with no subprocesses, network or bubblewrap. Runs locally and in CI. It covers: <ul><li>profile location, naming and hash</li><li>profile checks on temporary directories: symlink, hardlink count, owner, 0644-or-stricter mode with execute bits allowed, folders up to `$HOME`, and the profile folder overlapping the current folder or an `rw` mount, both when the folder exists and when it doesn't</li><li>refusal messages naming the path and the fix</li><li>refusal of unsafe current folders and of replaceable `bwrap` and masen executables</li><li>YAML strict decoding and validation, and the 1 MiB profile size limit</li><li>path and mode resolution, ordering, duplicate destinations and rename-protection self-binds</li><li>environment assembly and refusal of masen-set names</li><li>allowlist parsing and matching, including bare IPv6 addresses refused with the same rule in `profile` and `spec`</li><li>the full address-filter table, including embedded IPv4 addresses, and the exception lifted only by an equal IP-literal entry, never by a host name</li><li>that unlisted names are never passed to the resolver</li><li>`bwrap` argument generation, including the `--remount-ro` order, the writable default home, and self-binds under `rw` and `overlay` parents (never a host `--bind` under `overlay`)</li><li>the generated `ssh_config`: the masen block first; `Include` lines dropped and replaced by the comment, including `include`, `INCLUDE`, leading whitespace, `Include=path` and `Include` inside a `Host` or `Match` block; other lines kept unchanged, including a first word that only starts with `include` (such as `IncludeFoo`) and a commented-out `# Include`; a line longer than 64 KiB passed through</li><li>summary rendering, highlighting, escaping of sandbox strings and the refusal-list cap</li><li>`NO_COLOR`</li><li>flag handling and exit codes (`-h` exits 0, usage errors exit 125)</li><li>entries at a default path replacing the default and marked as replaced in the summary (`$HOME: ro`, `.: ro`, `.: overlay`, a hidden `/etc` entry such as `/etc/machine-id: ro`)</li><li>the current-folder checks (profile-folder overlap, refused executables, symlink check) still applying with `.: ro` and `.: overlay`</li><li>duplicate paths after expanding `~` and relative paths and cleaning (`~/x` with `/home/u/x`, `secrets` with `./secrets/`), within the profile and between the profile and `--mount`</li><li>the symlink check, from the profile and from `--mount`: refused when the path or a folder on the way is a symlink inside the current folder or an `rw` mount, for example `.git/hooks: ro` with `.git/hooks` replaced by a symlink to `~/.ssh`, and `secrets/key: hide` with `secrets` replaced by a symlink to another folder; the error names the symlink and its target. Allowed for symlinks outside writable places (`~/.gitconfig` into a dotfiles folder) and inside `ro` or `overlay` mounts</li><li>refused mount paths, from the profile and from `--mount`: `/`, `/proc` and a path below it (`/proc/1/root`), `/dev` itself, `/tmp` itself, `/run` itself, `/run/masen` and a path below it, `/etc/ssh/ssh_config`, including spellings that clean to them (`/proc/../proc`, `//`, trailing `/`); and allowed paths right next to them (`/dev/kvm`, `/run/user/1000/x`, `/tmp/x`, `/etc/ssh/ssh_known_hosts`); every entry of `spec.DevNodes` refused as a destination from the profile, from `--mount` and in `spec.Check` (`/dev/null`, `/dev/tty`, `/dev/console`, `/dev/pts`, `/dev/pts/0`, `/dev/shm/x`, `/dev/fd/3`, `/dev/stdin`, and spellings such as `/dev/./null`), while `/dev/kvm`, `/dev/ttyACM0` and `/dev/ptsx` are not refused</li><li>`--mount` parsing (mode suffix, paths containing `:`, default `ro`), merging with profile mounts, duplicate errors between the profile and the command line, and command-line mounts that hit the overlap or refused-executable checks</li><li>`--edit` flag handling: `--edit` and `--edit --profile NAME` accepted; `--edit` with `--mount`, `--dry-run` or a program (`masen --edit ls`) a usage error with exit 125; `masen ls --edit` passing `--edit` to `ls`; `-h` with `--edit` exits 0</li><li>the editor string: `$VISUAL` before `$EDITOR` before `vi`, blank values skipped, split on white space (`code --wait`), the copy's path appended last</li><li>the template: decodes with `Parse` to an empty profile, passes `spec.Check`, shows `mounts`, `allow`, `env` and all five modes, with a commented `dev` example; the first line names the folder for a default profile and the name for a named one; a folder path with a newline or another control character stays one comment line and the template still decodes to an empty profile</li><li>`Parse` and `spec.Check` on edited text: unknown field, bad mode, bad allow entry, bare IPv6, invalid and masen-set `env` names, `~user`, duplicates (`~/x` with `/home/u/x`, `secrets` with `./secrets/`), a relative and an absolute path not compared, refused mount paths for absolute and `~` paths, missing paths not an error, a text over 1 MiB</li><li>`ReadForEdit` on temporary folders: the same refusals as `Load` (symlink, hardlink, owner, mode, folders, size), an invalid existing profile returned without decoding, a missing named or default profile returned as not existing</li><li>`Save` on temporary folders: a new profile is 0600 and missing folders 0700 under umask 022 and 002 (tests that set the umask don't run in parallel); an existing 0644 or 0640 profile keeps its mode and inode count 1; a profile changed, replaced or created after `ReadForEdit` is a `*Conflict` and nothing is written; a profile or folder made group-writable after `ReadForEdit` is refused and nothing is created; a symlink placed at the profile path after `ReadForEdit` is refused or, if placed after the checks, replaced and not followed (its target unchanged); no temporary file and no created folder left after a failure</li><li>rename protection with the nearest enclosing mount: under `.` (`rw`), `a: ro` + `a/b/secret: hide` and `a: hide` + `a/b/secret: hide` give no self-bind; `a: rw` + `a/b/c: hide` binds `a/b` `rw`; `a: overlay` + `a/b/c: ro` binds `a/b` as an overlay; three levels `rw → ro → hide`, `rw → hide → ro` (explicit child), `ro → rw → hide` (only the folders below the `rw` mount are bound); and the invariant check (each self-bind has its effective parent's mode and a source below the parent's source) over every spec built in the package's tests. The old expectation of an `rw` self-bind under `a: ro` is removed.</li><li>the symlink resolver, from the profile and from `--mount`, with the current folder `rw`, `ro` and `overlay`: a chain from outside through a link in the project (`~/trusted-alias` → `project/planted` → `~/private`) refused, naming `project/planted`; the same with a relative target (`../project/planted`); an intermediate folder link reached through a target (`~/alias/sub` with `~/alias` → `project/dirlink` → `~/data`); a link inside an `rw` mount reached through a chain; a chain of three links entirely outside writable places allowed, with the final target as source; a loop refused with "too many levels of symbolic links"; a dangling chain refused as missing</li><li>the address filter: `64:ff9b:1:7f00:0:100:808:808` and every other `64:ff9b:1::/48` address refused for a host-name entry and allowed for an equal IP-literal entry; `64:ff9b::808:808` allowed and `64:ff9b::7f00:1` refused; the rest of the table unchanged (IPv4-mapped, 6to4, Teredo refused even when named)</li><li>profile file type before open: a FIFO with no writer (for `Load` and `ReadForEdit`) refused as "not a regular file" with the fix, run in a goroutine with a 5-second limit so a regression fails instead of hanging; a socket and a folder at the profile path refused the same way</li><li>starting profiles (`internal/profile`, whose tests import `spec`, test-only): every non-empty combination of `Starters()` (all subsets, in menu order), for a named profile and for a default profile (including a folder path with a newline), decodes with `Parse` and passes `spec.Check`; the decoded mounts, `allow` and `env` of a combination equal the ordered union of the single starters' entries, each path and value once; no two starters list one path with different modes (every pair); every mount path starts with `~/` and no mount has mode `dev`; every line has a comment; every `Adapt` line's comment ends with `adapt`; the header names every picked starter, says `UNVERIFIED` and names each starter whose `Verified` is false, and has the "adapt" lines when any picked line is `Adapt`; a key with no active entry is written commented out; `StarterText` with an empty or unknown selection panics</li><li>starters match the README: a test reads `../../README.md`, takes the first ```` ```yaml ```` block after the line starting with `**Claude Code.**` and after the line starting with `**Codex.**`, decodes each with `Parse`, and checks that it equals the decoded single-starter text of `Claude` and `Codex` (mounts in order with modes, `allow`, `env`); a missing marker or block fails the test with a message naming the README section, so renaming it can't silently skip the check</li><li>the menu's key decoder (`internal/menu`): every row of the key table; control bytes inside a pending sequence decoded again (`ESC [ CR` gives Enter, `ESC [ 0x03` and `ESC O 0x03` give cancel, `ESC O CR` gives Enter, `ESC [ ESC [ A` gives Up, `ESC 0x04` gives cancel), and `ESC a` still ignored, including `ESC O A`, `ESC [ 1 ; 5 A` and `ESC [ 2 ~` ignored up to their final byte, an arrow sequence fed byte by byte with no `Timeout` between bytes, `ESC` followed by `Timeout` giving Esc, `ESC` `Timeout` `[` `A` giving Esc and then two ignored bytes, `ESC ESC` giving Esc and a pending `ESC`; the menu's state and drawing as pure functions: Space toggles, Up and Down stop at the ends, lines cut to the width (width 10 and 1), including a title with wide characters (CJK) and with narrow non-ASCII ones, never longer than width − 1 columns when wide runes count 2, reverse video only with colour on, the menu leaving no final line of its own, and `hostrun`'s `starting from` line for no, one and two selections, built from `Starter.Name`</li><li>`overlay` refused for a FIFO and a socket, from the profile and from `--mount`, naming the path and the fix, without opening it (the FIFO case in a goroutine with a 5-second limit); a regular file and a folder still accepted</li><li>the `dev` mode: `ParseMode`, `profile.ValidMode` and the `--mount` suffix accept `dev` (`/dev/ttyACM0:dev`); `spec.Check` accepts `dev` on any path it can't refuse by name (`~/x: dev` and a missing `/dev/ttyACM0: dev` save fine). In `Build`, with a device reached through a symlink in a temporary folder outside the current folder (`t.TempDir()/dev0` → `/dev/null`, so the destination isn't a refused node): `dev` accepted with the `Device` flag; `hide`, `ro`, `overlay` and `rw` on it refused with the fix naming `:dev`, without opening it; `dev` on a folder, a regular file, a socket and a FIFO refused with their own fixes; a block device accepted with `Block` set (the first of `/dev/loop0`, `/dev/sda`, `/dev/vda`, `/dev/mmcblk0`, `/dev/nvme0n1` that exists, otherwise the case skips with a message); a missing device is the missing-path error; a symlink to a device inside the current folder is still refused by the symlink check</li><li>`bwrap` arguments for `dev`: `--dev-bind SRC DEST` with the resolved source, never a `--remount-ro` for it, and in path order with the other mounts; a `dev` entry below a hidden or read-only folder keeps that folder's arguments unchanged</li><li>summary for `dev`: highlighted like `rw` and sockets, the type shown, the note printed once when any `dev` entry exists and the block-device line only with a block device, no colour with `NO_COLOR`; the note's wording is compared with literal strings in the test, not with the production constants, so the text the README quotes stays pinned</li><li>starter merge with commented alternatives: a test-only starter list in which an earlier starter has `# - X` commented and a later one has `X` active writes `X` active in the later block</li><li>`bwrap.Args` with an `overlay` file source replaced after `Build` by a FIFO, a symlink or a device fails naming the path, without blocking (5-second limit) and without following the symlink</li></ul> | `go test ./...` |
| Integration | Real sockets on loopback with test servers, but no bubblewrap and no internet. Runs locally and in CI. It covers: <ul><li>proxy `CONNECT` and plain HTTP</li><li>the outgoing `Host` always being the checked host</li><li>the address filter and DNS rebinding with an injected resolver</li><li>the control channel: the `started` message, file-descriptor passing, received-descriptor validation, `MSG_CTRUNC`, the connection cap, signals and malformed input</li><li>the relay and `__connect` against the proxy</li><li>pseudo-terminal allocation, raw mode, window size and the input flush at the end</li><li>`--edit` in `hostrun` with a real editor process: `$EDITOR` (and `$VISUAL`) point to a test script written into `t.TempDir()` that records its arguments and rewrites, keeps or breaks the file, or exits non-zero; `HOME` and `TMPDIR` are temporary folders. Covered: a new profile saved with `saved <path>` and exit 0; an existing one replaced; an unchanged text creating nothing and exiting 0; `VISUAL` winning over `EDITOR`; extra arguments (`script --wait`) passed before the path; a missing editor exiting 125; a non-zero editor exit saving nothing and exiting 125; invalid text with `y` on stdin reopening the editor on the user's text and then saving, and with `n` or end of input leaving the profile unchanged or missing and exiting 125; a refused profile (mode 0664) never starting the editor; the profile changed by the script during the edit giving a conflict that keeps the copy; `SIGTERM` to masen during the edit saving nothing; `SIGINT` and `SIGTERM` to masen while it waits at the `edit again? [y/N]` prompt (invalid text, stdin a pipe kept open with nothing written; the test waits for the prompt on stderr, not a sleep) each exiting 125 within a bounded time with `received SIG…; <path> not changed`, the profile unchanged or missing, and the copy removed; `TMPDIR` empty again after every case except the conflict</li><li>`term.Stop` with a full input queue: the sandbox side in raw mode with no reader, host input written until the slave's input queue (`TIOCINQ`) stops growing and the writer blocks (waited for with a deadline, not a sleep); `Stop` then returns within 2 seconds, the host terminal's settings equal those from before `Start`, and the host descriptors are still open (`fcntl(F_GETFD)` succeeds)</li><li>`menu.Run` on a pseudo-terminal opened by the test (`term.OpenPTY`; a test-only import, `term` doesn't depend on `menu`): the slave is `in` and `out`, the test writes keys to the master and reads the drawing from it, waiting for expected output with a deadline, not a sleep. Covered: Down, Space, Enter returns the second row; Space on both rows returns both in row order; Enter alone returns nothing selected; a lone `ESC` returns cancelled after the timeout; `ESC` and then `[A` written 20 ms apart move up and don't cancel; Ctrl-C, Ctrl-\ and Ctrl-D cancel; closing the master (hang-up) cancels; a value sent on the signal channel returns `Signal` within a bounded time while no key is pressed; after every case the slave's termios equal those from before `Run`, pending input written after Enter is gone (`TIOCINQ` 0), and no goroutine of `Run` is left (the test reads one more byte written to the master after `Run` returned)</li><li>`--edit` with the starting text, in `hostrun` with the injected `isTerminal` and `menu`: not a terminal (stdin a pipe, the existing cases) gives the empty template and never calls the menu; stdin a terminal but stderr not (and the reverse) gives the template; a menu result of `Claude` puts `StarterText` for `Claude` in the copy (the editor script records the copy's content); nothing selected gives the template; cancelled exits 125 with `cancelled; <path> not changed` and nothing in `TMPDIR` or the home folder; a signal result exits 125 with `received SIGTERM; <path> not changed`; a menu error exits 125; an existing profile never calls the menu. `save it unchanged? [y/N]`: unchanged starter text with `y` saves (0600, `saved <path>`), with `n` or end of input prints `no changes` and exits 0 with nothing created, with `SIGINT` while waiting at the prompt exits 125 and removes the copy; unchanged template text and an unchanged existing profile never ask; starter text made invalid, then `y` at `edit again?` and the editor script restoring the starting text, asks `save it unchanged?`</li><li>`--edit` with `dev` entries: a text with `/dev/ttyACM0: dev` (missing on the test host) and `~/x: dev` saves, because the device rules apply only at run time; a text with `/dev/null: dev` gets the refused-path error and the `edit again?` prompt</li></ul> | `go test -tags integration ./...` |
| End-to-end | Builds the binary into a temporary folder outside every test project folder (masen refuses to run from inside the folder it sandboxes) and runs real sandboxes with a temporary `HOME` and profile folder, offline, against test servers on host loopback that the test profiles explicitly allow. Runs locally and in the CI `e2e` job; `overlay` tests skip with a message when `bwrap` is older than 0.11.0. Fails with a clear message if `bwrap` or unprivileged user namespaces are missing. It covers: <ul><li>the default filesystem view</li><li>every mount mode, from the profile and from `--mount`, including nested overrides, missing-path and duplicate-destination errors</li><li>renames of protected nested paths and their parent folders failing, and, under `.: overlay` with a nested entry, writes into the intermediate folders not reaching the host</li><li>hidden `/etc` files</li><li>an empty, writable, discarded home folder</li><li>no files created on the host</li><li>the environment being empty apart from the safe list</li><li>profile refusals: symlink, hardlink, ownership, permissions, the profile folder inside the current folder or an `rw` mount</li><li>refusal of unsafe current folders</li><li>allowlisted HTTP and HTTPS through the proxy with curl and git</li><li>the ssh `ProxyCommand` route through `__connect`, checked with `ssh -G` and with a tunnel to a local test server, on a host whose `/etc/ssh/ssh_config` has an `Include` of root-owned drop-ins (stock Debian and the Ubuntu CI runner)</li><li>refusals of other hosts, ports and internal addresses</li><li>no DNS and no direct connections</li><li>exit codes and signal forwarding</li><li>pseudo-terminal behaviour and `TIOCSTI` containment</li><li>`--dry-run`, including refusals during a dry run</li><li>exit code 125 when the sandbox setup fails, for example with a forced `bwrap` error</li><li>entries at a default path: `$HOME: ro` shows the real home read-only, and `.: overlay` leaves the host's current folder unchanged after the run</li><li>refused mount paths (`/`, `/proc/self`, `/dev`, `/tmp`, `/run`, `/run/masen`, `/etc/ssh/ssh_config`) exit 125 before any sandbox starts, while a mount below `/run` and below `/tmp` works</li><li>host abstract Unix sockets unreachable</li><li>the symlink check: a planted `.git/hooks` symlink to a fake `~/.ssh`, and a `secrets` folder replaced by a symlink with `secrets/key: hide`, both exit 125 before any sandbox starts, naming the symlink and its target. `~/.gitconfig` as a symlink into a dotfiles folder outside the project mounts fine.</li><li>no host files or folders created during any run, including runs with mounted symlinks (checked by comparing host folder listings before and after)</li><li>`--edit` with the built binary and an `$EDITOR` script: `masen --edit` in a project folder creates `~/.config/masen/` (0700) and the default profile (0600), and a following `masen --dry-run true` in the same folder shows the saved mount in its summary; `masen --edit --profile NAME` run from the temporary home folder, where a run is refused, works; `--edit` with `--mount`, `--dry-run` or a program exits 125; the editor exiting non-zero leaves no file or folder in the home and temporary folders</li><li>`--edit` inside the sandbox: `/run/masen/masen --edit --profile NAME` with the profile folder mounted `ro` fails, and with no mount it writes only into the in-memory home; the host's profile folder is byte-for-byte unchanged afterwards</li><li>restrictive parents of nested mounts: with `a: ro` and `a/b/secret: hide`, writing into `a/b` fails inside the sandbox, `a/b/sibling` stays readable, and the host's `a/b` is unchanged after the run; with `a: hide` and `a/b/secret: hide`, `a/b/sibling` isn't visible</li><li>the symlink chain `~/trusted-alias` → `project/planted` → `~/private` exits 125 before any sandbox starts, naming `project/planted`</li><li>a FIFO as the profile: `masen --dry-run true` exits 125 with the "not a regular file" refusal, within the harness's time limit</li><li>`--edit` of a new profile on a real terminal: the built binary runs with a pseudo-terminal slave (opened by the test) as stdin, stdout and stderr, and an `$EDITOR` script that leaves the file unchanged and records its content. The test waits for the menu on the master, sends Space and Enter, and checks that the script saw the `Claude` starter text; at `save it unchanged? [y/N]` it sends `y` and a newline, and `masen --dry-run true` afterwards shows the `Claude` hosts in its summary (with the starter's mount paths created in the temporary home, so the run's missing-path check passes). A second case sends Esc: exit 125, nothing created in the home or temporary folders, and the pseudo-terminal's termios equal those from before. The existing `--edit` cases, whose stdin isn't a terminal, keep getting the empty template unchanged.</li><li>`overlay` on a FIFO (`--mount FIFO:overlay`, with and without `--dry-run`) exits 125 with the refusal, within the harness's time limit</li><li>devices: a symlink `~/devlink` → `/dev/null` in the temporary home (outside the project), mounted `~/devlink: dev`, opens for reading and writing inside; `/dev/fuse: dev` or `/dev/net/tun: dev`, the first that exists (otherwise skipped with a message), opens for reading and writing; `/dev/net: ro` (a folder holding the 0666 `/dev/net/tun`) leaves `/dev/net/tun` visible but opening it fails with "Permission denied" (skipped without `/dev/net/tun`); the summary shows the `dev` entries highlighted with the note</li><li>device refusals, each exiting 125 before any sandbox starts and naming the path and the fix: `--mount /dev/null:dev` and `--mount /dev/pts:dev` (the sandbox's own nodes), `--mount ~/devlink:ro` and `:hide` (fix names `:dev`), `dev` on a folder, a regular file and a socket, and `--mount /dev/masen-missing:dev` (missing path)</li><li>the `/dev` list stays complete: inside a sandbox started by the built binary, once with a pseudo-terminal and once without, `ls -A /dev` and `ls -A` of `/dev/pts` and `/dev/shm` list only names covered by `spec.DevNodes` (the test imports `internal/spec`); a new node from a bubblewrap update fails here</li></ul> | `go test -tags e2e -count=1 ./e2e/...` |
| Race | Unit and integration tests under the race detector, mainly for the concurrent packages (`control`, `term`, `menu`, `proxy`, `sandboxinit`, `hostrun`). Runs in the CI `check` job (amd64) only: on the arm64 development machine ThreadSanitizer refuses to start (unsupported VMA range). Locally, developers of concurrent code run their integration tests with a high `-count` instead. | `CGO_ENABLED=1 go test -race -tags integration ./...` |
| Cross-build | Both release targets compile statically. Runs in CI. | `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o /dev/null ./cmd/masen && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o /dev/null ./cmd/masen` |

Integration and end-to-end tests live in files with the build tags `integration` and `e2e`. End-to-end tests live in the top-level `e2e/` package.

**Asynchronous state: wait, don't sample.** Values set by another goroutine (channels such as `Started()`, counters such as `Refused()`) lag the event that triggers them. Two flaky tests had this cause (004's `TestConnectionCap`, 010's `TestStartedSentBeforeLookup`). The rules, for tests and production code alike:
- Wait for a positive condition with a deadline instead of reading it once.
- Output that a goroutine copies from a process or a pseudo-terminal is read only after that copier has finished (its end of file, or after it was stopped and waited for), never right after the process exits; a buffer a running copier still writes to is read only under the same lock the copier holds. Two end-to-end tests broke this (`withPTY`'s timeout path, the starter tests' `output()` right after exit).
- Check a negative condition (something did not happen) only after a synchronisation point that guarantees it would have happened, such as the listener's `Done()`.
- In production code, update counters and state before the action the other side observes (closing, answering).
- Run the integration tests of concurrent packages locally with `-count=20` or more as part of a full `go test -tags integration -count=20 ./...` run, not only the one package, since the flakiness showed up only under parallel load.

**Vulnerability findings.** `govulncheck` fails (non-zero exit) only when masen's code reaches a vulnerable symbol. Then the fix is mandatory: bump the module or the Go version, even if that raises the `go 1.24.0` floor, and record the new floor here. A finding reported only for a required module, with no vulnerable symbol called, exits 0; it is accepted and recorded with the Planner's decisions, and the module is bumped when a fixed version fits the floor or the floor is raised for another reason. Example: GO-2026-5024 in `golang.org/x/sys` v0.41.0 (fixed in v0.44.0, which needs `go 1.25.0`) is not called and is accepted.

## Key decisions
| Decision | Alternatives considered | Reason |
|---|---|---|
| The proxy is reached through file-descriptor passing over an inherited `socketpair` | A Unix socket file mounted into the sandbox; an abstract Unix socket; pasta or slirp4netns | The vision forbids creating files on the host. Abstract sockets are bound to the network namespace, so the sandbox can't reach them. pasta and slirp4netns bring back IP-based filtering and a real network stack. A `socketpair` needs no file and works across namespaces. |
| One binary with hidden `__init` and `__connect` roles, bind-mounted at `/run/masen/masen` | Separate helper binaries; `socat` or `nc` | The vision requires a single binary with no dependency besides bubblewrap. `/run` is the sandbox's private tmpfs, so nothing is created on the host. |
| Pseudo-terminal relay for terminal sessions, with bubblewrap's `--new-session` underneath | `--new-session` only | Chosen with the user. `--new-session` alone breaks `/dev/tty`, password prompts and job control. With the relay, `TIOCSTI` reaches only the sandbox's own terminal, and no host terminal descriptor ever enters the sandbox. |
| The pseudo-terminal is opened with `x/sys/unix` | `github.com/creack/pty` | Agreed with the user. It's about 30 lines and adds no extra module. |
| A generated in-memory `/etc/ssh/ssh_config` with `ProxyCommand` | `GIT_SSH_COMMAND` only | Chosen with the user. It covers ssh, scp, rsync and git over SSH the same way, and the host file is untouched. |
| The generated `ssh_config` drops the host's `Include` lines | Inlining the included files on the host side; exposing each included file through its own `--ro-bind-data` mount (owned by the user, so ssh accepts it); a config with only the masen block | Found in the 015 end-to-end work: ssh refused the root-owned drop-ins (they appear as `nobody` in the user namespace) and exited 255 on stock Debian and Ubuntu. Inlining or exposing needs a host-side copy of OpenSSH's `Include` rules (globs, relative paths, nesting, `Host`/`Match` scope); that is more code to audit, and an `Include` naming a path outside the sandbox's view would carry host content in that no spec entry and no summary line shows. Dropping is a small line filter, never grants anything, and loses only drop-in settings, which fall back to OpenSSH's defaults. Keeping the rest of the host file keeps settings written there directly. |
| YAML profiles with `go.yaml.in/yaml/v3` and strict decoding | TOML (`BurntSushi/toml`); a custom line format | The user chose YAML. Pitfalls are contained: every field is a string or a list of strings, values are checked against fixed sets, duplicate keys are rejected by the parser, only one document is allowed, and the summary shows the resolved result. Cost: a larger parser to trust. |
| Third-party Go modules are allowed, but limited to `go.yaml.in/yaml/v3`, `golang.org/x/term` and `golang.org/x/sys` | Standard library only | Chosen with the user. Each further module needs a recorded decision, to keep the audit surface small. |
| Standard library `flag` for the CLI, with `ContinueOnError` | cobra, urfave/cli; `flag.ExitOnError` | Chosen with the user. It stops at the first argument that isn't an option, and v1 has only three options. `ExitOnError` would exit 2 on usage errors and clash with the program's own exit codes. |
| A repeatable `--mount PATH[:mode]` option, added on top of the profile | Profile only | Chosen with the user, following the vision's *Mounts* bullet. It allows one-off mounts without editing a profile. Command-line mounts get the same checks as profile mounts, and duplicates are errors instead of overrides, so there's only one set of rules. The summary marks them. |
| Mount entries at `/`, `/proc` and below, `/dev`, `/tmp` and `/run` themselves, `/run/masen` and below, `/etc/ssh/ssh_config` and the sandbox's own `/dev` nodes (`spec.DevNodes`) are refused; everything else, including other paths below `/dev`, `/run` and `/tmp`, is allowed | Allowing everything; refusing all of `/dev`, `/run` and `/tmp`; allowing `/tmp` and `/run` themselves as default-path replacements | Decided with the user. These paths would replace the sandbox's whole view or the parts masen relies on (its own `/proc`, the minimal `/dev`, the private `/tmp` and `/run`, its binary, the generated ssh route). Mounting the host's `/tmp` or `/run` whole would also expose every socket in them. Paths below `/dev`, `/run` and `/tmp` are legitimate needs such as `/dev/kvm` or agent sockets. |
| Refuse mount entries whose path, or a folder on the way, is a symlink inside the current folder or an `rw` mount | Following such symlinks, as the vision's "a mounted path that is a symlink exposes its target" alone would allow; refusing all symlinked mounts | Decided with the user. The agent could plant the symlink in one run, and the next run would mount its target (for example `~/.ssh` in place of `.git/hooks`) while the summary looks unchanged. Symlinks outside writable places, such as dotfiles, stay useful and safe. This also means bubblewrap never has to resolve a destination through a symlink the agent controls. |
| Plain HTTP: the outgoing `Host` is always the checked host, set in `ReverseProxy.Rewrite`, instead of refusing a mismatched `Host` header | Refusing requests whose `Host` header differs (the vision's earlier wording) | From the devil's advocate review, accepted by the user. Go's server takes the host from the absolute-form URL, so comparing headers is fragile. Overwriting guarantees the server only ever sees the checked host, which is the vision's actual goal: no other tenant on a shared IP. |
| One `allow` list with an optional `:port` | Separate `allow` and `tunnel` lists, as in `docs/IDEAS.md` | One concept, one list. The port alone says what is permitted. |
| Exact host-name matching, with no wildcards | `*.example.com` patterns | The vision asks for matching by name. Wildcards widen access silently and can be added later. |
| The allowlist is checked before any name resolution | Resolving first and then filtering | Unlisted names never reach DNS, so the proxy can't be used as a DNS channel. |
| Intermediate folders of nested mounts are bind-mounted onto themselves | Accepting that the agent can rename them | From the devil's advocate review. Mount points can't be renamed, so a hidden or read-only nested path can't be moved aside and replaced within the run. |
| masen refuses a `bwrap` or masen executable inside the current folder or an `rw` mount | Trusting the host `PATH` | From the devil's advocate review. The agent could replace them, and the next run would execute its code on the host. |
| The relay port is `127.0.0.1:3128` | `127.0.0.1:8080` (from `docs/IDEAS.md`) | 8080 is a common development-server port that programs in the sandbox may want. 3128 is the conventional proxy port. |
| The default profile is `project-<hash>.yaml`, where the hash is SHA-256 of the physical path truncated to 128 bits | The full hash; an encoded path as the filename | The prefix keeps default profiles recognisable next to named ones. The physical path makes symlinked routes to the same folder share one profile. 128 bits is enough to avoid collisions. |
| No messages during the run; refused requests are listed after it, escaped and capped | Live log lines on stderr | Live output would garble agent TUIs that share the terminal. The `403` body tells the client the reason. Escaping and the cap keep sandbox-controlled strings from flooding or driving the host terminal. |
| masen's own errors exit with 125, and 126 or 127 for not executable or not found | 1 for every error | This follows the `env`, `docker` and `podman` convention, so callers can tell masen's errors from the program's. |
| The internal-address filter is lifted only by an IP-literal allow entry equal to the address | Also lifting it for a host-name entry that names that host | Now also a vision decision (*Internal addresses only through IP-literal entries*); first taken from 009-proxy's plan, when the vision's wording still allowed both readings. A name can't be told apart from a rebinding attack, because its addresses come from DNS. An explicit address in the profile and the summary is unambiguous. Reaching `localhost:8080` needs `127.0.0.1:8080`. |
| Rename-protection self-binds take their parent's mode (`--bind` under `rw`, `--overlay-src`/`--tmp-overlay` under `overlay`) | `--bind P P` for every writable parent (the earlier wording) | Found while planning 008-bwrap. A host `--bind` under an `overlay` parent would make the host folder writable, breaking the `overlay` promise. |
| The parent for rename protection is the nearest enclosing mount of any mode; self-binds only when it is `rw` or `overlay` | The nearest *writable* enclosing mount (the implementation until the 2026-12 review) | Found by an external review (finding P1) and reproduced: with `.` `rw`, `a: ro` and `a/b/secret: hide`, `a/b` was bound `rw` from the host, undoing `a: ro`; under `a: hide` it brought back the hidden siblings. The nearest parent decides what the sandbox sees, so only it can say whether a rename is possible. With this rule, self-binds never change what is visible or writable, so they can stay out of the summary. |
| Symlinks are resolved by masen's own component-by-component resolver, which checks every link it meets, including links inside targets, and produces the mount source | Checking only the configured path's components and resolving the source with `EvalSymlinks` (the implementation until the 2026-12 review) | Found by an external review (finding P2) and reproduced: `~/trusted-alias` → `project/planted` → `~/private` mounted `~/private`, because the planted link was met only inside `EvalSymlinks`. One resolver for the check and the source means the mounted path is the checked path. The cost is about 40 lines that copy the kernel's rules (relative and absolute targets, the 40-link limit). |
| Local-use NAT64 (`64:ff9b:1::/48`) is refused as a whole for host-name entries; the equal IP-literal exception still applies | Reading the embedded IPv4 address as /96 (the implementation until the 2026-12 review); decoding all RFC 6052 prefix lengths | Found by an external review (finding P3) and reproduced: `64:ff9b:1:7f00:0:100:808:808` passed as `8.8.8.8` but holds `127.0.0.1` in the /48 encoding. masen can't know the local network's prefix length, and trying every length would refuse almost everything anyway. Public hosts don't publish local-use NAT64 addresses, so refusing the block costs nothing in practice. |
| `term.Stop` ends a blocked master write with a write deadline before it waits for the input copier | Flushing the slave's input queue (`TCIFLUSH`) to make room; closing the master first | Found by an external review (finding P2) and reproduced: with the program not reading, `Stop` hung forever and the host terminal stayed in raw mode. The master is already in Go's poller, so a deadline is the standard, race-free way to wake a pending `Write`. Closing the master first would cut off the output that is still being drained. |
| Profiles are `Lstat`ed before they are opened, then opened with `O_NONBLOCK`, and the descriptor must match the `Lstat` | Opening with `O_NONBLOCK` and checking only after the open | Found by an external review (finding P2) and reproduced: a FIFO profile with no writer hung `masen` and `--dry-run` in `open`. Checking the type first means special files are never opened, so there are no side effects of opening devices. `O_NONBLOCK` and the descriptor match cover a path swapped in between. |
| Keep the `go 1.24.0` floor and accept module-only vulnerability findings that masen doesn't call | Raising the floor to 1.25 for x/sys v0.44.0 | Debian 13 ships Go 1.24, and the vision expects masen to build there. govulncheck shows the vulnerable code isn't reached. A called finding always wins over the floor. |
| A race-detector scope in CI only | No race checks; race checks locally | ThreadSanitizer doesn't run on the arm64 development machine, but works on the amd64 CI runner. The concurrent packages need it most. |
| Profiles larger than 1 MiB are refused | No limit | Added in 003-profile. Real profiles are a few hundred bytes; the limit keeps a huge file, for example one written by mistake, from exhausting memory. |
| Resolver, dial and upstream failures answer `502` and aren't recorded as refusals | Recording every non-`200` answer in the after-run list | Found in 009-proxy. The list shows what the sandbox was denied; a permitted request that failed upstream wasn't denied, and the `502` body tells the client why. |
| Packages are connected only through `hostrun`: `spec` takes its own `Input` type instead of a `profile.Profile`, `summary` has its own `Refusal` type instead of `proxy.Refusal`, and `proxy` takes any `net.Listener` instead of importing `control` | Direct imports between the component packages | Found while planning P2 to P4. Components can be built and tested in parallel, and each package's dependency list stays short for the audit. The cost is a few field-by-field mappings in `hostrun`. The rule applies to production code: a `_test.go` file may import another component package to check a value the two must share, as `sandboxinit`'s test does with `bwrap.ControlFD`, because test imports aren't linked into the binary and can't create a cycle as long as the imported package doesn't depend back on the tested one. |
| `--edit` runs the editor string split on white space, with no shell | `sh -c '<editor> "$@"'`, as git does; taking only the first word | No shell to reason about, and the result is the same on every host. `code --wait` and similar strings work. Cost: an editor path containing a space needs a wrapper script or a symlink. |
| `--edit` edits a copy in a private temporary folder, never the profile itself | Editing the profile in place; a copy inside `~/.config/masen/` | The profile on the host changes only on a valid save, as the vision requires, and nothing is created in the profile folder when the user quits or the text is invalid; the folder may not even exist yet. |
| Unchanged text after the editor means "no changes": nothing is saved, exit 0 | Saving whenever the editor exits 0; detecting a write by the file's modification time | Covers quitting without saving and saving an untouched template, so `masen --edit` followed by `:q` never creates a profile. Comparing bytes needs no timestamps and works with every editor. For text from built-in starting profiles the vision adds `save it unchanged? [y/N]`, asked at the same point, before any check. |
| `Save` checks again, refuses a profile changed since the editor opened (same inode and bytes, or still missing), and writes a new file that it `rename`s or `link`s into place, keeping the old permissions | Writing in place with `O_TRUNC`; last writer wins; `renameat2(RENAME_NOREPLACE)` | Atomic: a crash never leaves half a profile. Nothing follows a symlink at the profile path. Concurrent edits by the user aren't lost silently, and the conflicting text is kept for merging. `link` refuses an existing target on every local file system. Keeping the mode meets "permissions of existing files are never changed". |
| Edited text is checked by `profile.Parse` plus a new `spec.Check`, which also refuses masen's own paths (`/proc`, `/run/masen`, ...) given as absolute or `~` paths | Only `profile.Parse`; a copy of masen's variable names in `profile` | The vision's save checks include `env` names masen sets and duplicates after expanding `~`, and those rules live in `spec`. Calling `spec` from `hostrun` keeps one copy of each rule and keeps `profile` and `spec` independent. A refused path is wrong in every folder, so it is reported at save time, not only at the next run. |
| A failing editor (non-zero exit or signal) aborts the edit without a reopen offer | Offering to reopen; saving the text anyway | A failing editor usually means the user wanted out (`:cq` in vi) or the editor broke; saving or asking would act against that. This is how `git commit` treats it. |
| While the editor runs, masen catches `SIGINT` and `SIGQUIT` and drops them, and forwards `SIGTERM` and `SIGHUP`, then aborts | Ignoring the signals with `SIG_IGN`; dying with the default action | Ctrl-C belongs to the editor. `SIG_IGN` would be inherited by the editor; dying would leave the editing copy behind and the editor orphaned. |
| Signals stay caught for the whole `--edit` session; at the reopen prompt and between steps, any of the four aborts, removes the copy and exits 125 | Restoring default handling after the editor exits (the earlier text), and accepting a leftover copy after Ctrl-C at the prompt | Found by the Planner while planning 035-hostrun-edit: the earlier text both restored default handling and promised removal "on every exit path". Ctrl-C at the prompt is a normal way to say no, so it must clean up like declining does. The cost is reading the prompt line in a goroutine. |
| No agent-specific code for Claude Code or Codex; the README examples are built from their documentation and source, with what is unverified stated | Testing the agents in CI; changing the proxy for them | The vision's non-goals rule out agent support. Both agents read the standard proxy variables and use only HTTPS on port 443 to fixed hosts, which the proxy already handles. Running them needs accounts and network, which the offline test scopes don't have. |
| End-to-end tests also run in CI, with `overlay` tests skipped on older bubblewrap | End-to-end tests locally only | From the devil's advocate review, accepted by the user. Isolation regressions are caught on every push. Relaxing the AppArmor sysctl affects only the throwaway CI runner. |
| The starting-profile menu is a new package `internal/menu`, built on `x/term` raw mode and `x/sys/unix` `Poll`, with hand-written VT100 drawing | A TUI library (bubbletea, tview, survey); putting it into `internal/term` or `hostrun` | The vision's checkbox menu needs about 200 lines. No new module, as the module rule requires. `term` is the sandbox relay and shares only raw mode with it (and `term.OpenPTY`, used by the menu's tests); a package of its own keeps the decoder and drawing testable alone and gives the auditor one place to read. |
| The menu reads the terminal only in its own loop, waiting with `Poll` on the input and a wake-up pipe, never in a background goroutine | A reader goroutine and a channel, as the `edit again?` prompt does | A reader still blocked in `read` after Enter would swallow the editor's first keystroke. `Poll` with a pipe also gives the 100 ms lone-Esc timeout and the wake-up on a signal without a second reader. The line prompts keep their goroutine, because after them masen either exits or starts the editor only once that read has returned. |
| A lone Esc is told apart from an arrow key by a 100 ms timeout after `ESC` | No timeout (Esc only as `ESC ESC`); 25 ms or 1 s | The vision names Esc as cancel. 100 ms keeps split arrow sequences over ssh intact, as vim's `ttimeoutlen` default does, and the delay on a real Esc is hardly noticeable. |
| The menu cuts lines counting every non-ASCII rune as 2 columns | `github.com/mattn/go-runewidth`; counting runes (the first implementation) | Found by the 2026-12 code review: counting runes let a wide-character title wrap and garble the redraw. A width table would be a fourth module for a cosmetic gain; overcounting only cuts some lines early, and never wraps. |
| The menu prints no final line; `hostrun` prints `masen: starting from …` from the starters' names | The menu taking each name from the first word of its row (the first implementation) | Found by the /simplify review: the first-word rule was hidden and broke names with spaces, and "the empty template" is profile knowledge the menu shouldn't have. |
| Signals are caught from the end of the profile checks, before the menu, and a signal during the menu restores the terminal and exits 125 | Catching them only once the editing copy exists (the earlier rule) | In raw mode Ctrl-C is a byte, but `kill` or a closed terminal still sends signals; with default handling they would kill masen with the terminal left raw. Catching them earlier costs nothing, since nothing exists yet to clean up. |
| Built-in starting profiles are Go data in `internal/profile/starter.go`, rendered and merged by `StarterText` | Embedded YAML files (`embed`); a new package; one text per combination | The merge needs entries one by one with their comments; decoding YAML would lose the comments. `profile` already owns the template and its header, so the new-profile text lives in one place, and `profile`'s dependencies don't change. |
| A unit test reads `README.md` and compares the decoded README examples with the single starters | A documented manual rule; generating the README block from the code | The vision requires the same content, and a test catches drift in either direction on every `go test`. Comparing decoded profiles leaves the wording of comments free. Generating the README would need a build step. Cost: a test depends on the README's section markers, and fails loudly if they change. |
| `overlay` is refused for anything but a regular file or a folder | Reading special files with a limit or `O_NONBLOCK`; leaving it | Found while checking the device question on 2026-12-09: `masen --dry-run --mount FIFO:overlay true` hangs, and `overlay` on a device opens it on the host. An in-memory copy of a FIFO or device has no meaning, and the profile code already refuses to open special files for the same reasons. |
| Devices only through the mode `dev`, emitted as `--dev-bind` and never remounted read-only | `--dev-bind` for every device met under any mode; a `devices:` key or `--device` option; keeping `nodev` | The vision's choice (*Devices through a separate mode `dev`*). Verified with bubblewrap 0.12.0: `--bind` and `--ro-bind` always add `nodev`, `--remount-ro` adds it too, and a read-only mount doesn't stop a device being opened for writing. So `--dev-bind` is the only working form, and a mode other than `dev` could only produce a dead node. |
| The `dev` rules run in `spec.Build` from the `Lstat` of the resolved source; `spec.Check` doesn't apply them | Checking the type in `Check` at save time | Only the host knows whether a path is a device, and a named profile is used on machines where the device may be missing at the time of the edit. The vision lets `--edit` save such entries. Using the resolved source makes `/dev/serial/by-id/...` symlinks work and is the path that is actually mounted. |
| The sandbox's own `/dev` nodes are one constant, `spec.DevNodes`, and an end-to-end test compares it with what bubblewrap's `--dev` actually creates | Reading the list from bubblewrap at run time (listing a probe sandbox); refusing everything bubblewrap might create by pattern | The list is built by bubblewrap, not by masen, so it can change with a bubblewrap update. A constant is auditable and costs nothing at startup; the test turns any drift into a failing build instead of an unprotected node. |
| Block devices are allowed with `dev`, like character devices (`fs.ModeDevice`) | Refusing block devices | The vision allows them; the summary names the type and warns that a block device exposes the whole disk or partition. |
## Assumptions and open questions
**Assumptions:**
- The GitHub Actions `ubuntu-latest` runners provide a C toolchain for `CGO_ENABLED=1`, which the race scope needs.
- `XDG_CONFIG_HOME` is not honoured. The vision fixes `~/.config/masen/`.
- `/var`, `/opt` and `/srv` are not in the default view, following the vision's list. Users mount them when needed.
- The generated `ssh_config` exists only if the host has `/etc/ssh/ssh_config`. bubblewrap can't create a new file inside the read-only `/etc`. Without it, ssh has no route out, which is safe.
- The GitHub Actions Ubuntu runners keep allowing the AppArmor sysctl change needed for the end-to-end job.
- `--edit` assumes a writable `$TMPDIR` (or `/tmp`) on the host for the editing copy. Without one, masen exits 125 before the editor starts.
- The Claude Code and Codex facts under *Integrations* are as of 2026-12-09 (Claude Code's documentation, Codex source at e8bc202). Both change often; the README examples must be rechecked when they stop working, and the starting profiles change with them (the README test enforces it).
- The menu's terminal understands `\r`, `ESC[nA`, `ESC[K` and `ESC[7m`, as every terminal emulator in use does. `TERM=dumb` and windows with fewer rows than the menu are not handled specially: the drawing may look wrong there, but the keys and the result are right.
- Devices: the user namespace keeps the user's supplementary groups for permission checks on device nodes (verified with `/dev/gpiochip0` and the `gpio` group). A device must exist when masen starts; hot-plugged devices and devices that reappear under another name aren't followed, and the user restarts masen for them. `/dev/kvm` and block devices weren't opened on the development machine (no `kvm` or `disk` group); they are expected to behave the same, because the kernel rule doesn't depend on the device.
- The menu's `Verified` marks change only in code: a starter becomes verified through a feature after the user's manual run is recorded in the README (038). masen keeps no record of what the user has run.

**Open questions:**
- **Client compatibility:** curl and git over HTTPS are verified by end-to-end tests, and the ssh route is verified with a local tunnel. pip, npm, go, Node `fetch`, Claude Code and Codex are expected to work from their documentation (Claude Code) or source (Codex), but none has been run through masen's proxy. Add pip, npm, go and Node `fetch` to the end-to-end tests where the toolchains are installed.
- **Checks and mounts are not atomic:** masen resolves and checks paths, and then bubblewrap opens them again when it mounts. A second sandbox running at the same time in the same project could change a symlink in between. A single run is not affected, because its sandbox doesn't exist yet while the checks run. Closing this would need mounting from descriptors opened during the check, which bubblewrap's arguments don't offer.
- **Claude Code and Codex under masen:** they need accounts and the internet, so they can't be in the offline test scopes. Before the README examples are called working, the author runs each example by hand once (start, one model request, a token refresh if possible, a refused host listed after the run) and records the result in the README. Unknown until then: the exact mounts each needs besides its credentials and installation (for example `~/.claude.json`), whether `overlay` is enough for them, whether login inside the sandbox works with a pasted code or device code, and whether Codex's own sandbox starts inside masen's or must be turned off.
