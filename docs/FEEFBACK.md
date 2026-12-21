# masen review and change plan

Reviewed `89f9bac` on 2026-12-21 against `db9765f`. **Fix draft recovery first.** The quick start works, the menu handles fragmented keys and the original dead code is gone. The main remaining simplification is to stop parsing the same profile several times per run.

Use **A–F** below for new work. The [previous planner notes](FEEDBACK-for-planner.md) refer to the old review, available with `git show 130cf7e:docs/FEEFBACK.md`. Update examples and message assertions in the same patch as any change to user-visible behavior.

## Usability

| Workflow | Assessment | What a user experiences |
|---|---|---|
| First run | Good | The README went from 683 to 138 lines. Both smoke tests work without a profile. The minimal template runs without agent credentials. |
| Daily use | Good | Named launches, menu controls, available names on mistakes and the selected name in the summary make the next step clear. See B for one hang. |
| Editing and recovery | Mixed | Invalid text can be repaired with `--edit`. A failed disk write can discard the user's only complete draft. |
| Scripts | Mixed | Stdout stays clean for piped commands. Exit 125 has several meanings and the promised error prefix can appear mid-line. |

These are judgments from code review and hands-on CLI checks. I did not run a user study.

## What changed since the first review

| Original task | Result at this revision |
|---|---|
| 1. Terminal | Fixed the original split-arrow and terminal restoration cases. Added a footer, size checks and signal tests. |
| 2. Save checks | Project-relative duplicates and profile-folder overlap are detected. Import refuses an overlapping project before reading the template. The save policy changed intentionally, as described below. |
| 3. Commands and ports | Rechecked empty executables, NUL, malformed brackets and `::3000`. All report errors. An empty later argument still works. |
| 4. First use | Minimal and advanced templates are separate. Missing profiles, empty lists and unknown names get distinct guidance. Mount hints identify the source. |
| 5. Rule ownership | `spec` owns the value rules. The two old allowlist disagreements, `a..b` and `a:080`, are rejected consistently. See E for repeated calls. |
| 6. Dead code | All five targets addressed, including the test-only filesystem, provenance and unused wrapper. |
| 7. Bookkeeping | Simpler flags, grouped mount metadata, distinct writable sources and deferred relay cleanup are in place. |
| 8. Saving | Checked reads are shared. Writing, publishing and syncing are separate. A sync failure reports that the profile is in place. See A. |
| 9. Documentation | Short README, 11 manual pages and tests of YAML examples. See D for instructions that still fail in practice. |
| 10. Tests and comments | Original stale comments, developer-home dependency, fixed test ports, descriptor cleanup and build defaults addressed. See F for smaller follow-ups. |

Keep the current policy of **saving invalid text and reporting exit 125**. This follows the project's [architecture](ARCHITECTURE.md) and tests. Launch refuses the profile until repaired. Missing tools and mount sources can still be resolved later.

## A. High priority — keep the complete draft on save failure

**Reproduced twice with `--edit` in disposable homes.** In both cases the editor succeeded, masen exited 125 and the original profile stayed intact.

- With the config directory set to mode `0500`, creation of the temporary file failed. The complete draft disappeared.
- With a 256-byte file-size limit in the child process, the editor replaced the 84-byte copy by renaming a prewritten 728-byte draft onto it. The save left a 256-byte hidden file beside the original. The complete draft disappeared again.

There are two independent cleanup mistakes.

1. In [writeTemp](../internal/profile/edit.go#L141), the error returns after file creation assign `""` to the named result `name` before the defer runs. The defer tries to remove that empty path. Use `f.Name()` or capture a stable local for cleanup on chmod, write, sync and close errors.
2. In [session.save](../internal/hostrun/session.go#L210), the ordinary error branch returns `false` for `kept`. The [defer in edit](../internal/hostrun/session.go#L102) then removes the private folder. Keep the draft and print its escaped recovery path when saving fails before publication. Retain the distinct cases for conflicts, oversized text and a published profile with a directory sync error.

**Verify** both `--edit` and `--import` with an injected save failure. Assert exit 125, original unchanged or absent, one complete private copy at the reported path and no partial file in the config directory. Also force a write failure **after** `CreateTemp` in a subprocess, for example with `RLIMIT_FSIZE` and ignored `SIGXFSZ`. The current [failure tests](../internal/profile/edit_test.go#L414) deny creation or fail after publication. Keep the sync tests and update [recovery instructions](../manual/import-edit.md#L124).

## B. Medium priority — bound the wait after a menu signal

**Reproduced** on a 24×80 pseudo-terminal with two entrypoints. Have the launcher ignore `SIGHUP` before executing masen. Wait for the footer, then send `SIGHUP` to masen. The screen cleared and the terminal settings were restored, but the process was still alive after 2.5 seconds and needed cleanup. Inherited ignored `SIGINT` behaved the same way.

[endBySignal](../internal/hostrun/hostrun.go#L77) resets the handler, sends the signal to itself and waits forever in `select {}`. Reset can restore an inherited ignore disposition. Handle a failed send and bound the wait so the existing `128+N` fallback can run if the signal does not terminate masen.

**Verify** by extending [TestMenuSignalEndsMasenBySignal](../e2e/entrypoint_test.go#L47) with both inherited dispositions in the child only. Check prompt exit and restored terminal state. Preserve signal termination under normal INT, TERM and HUP handling, exit 131 for QUIT and cancellation with 125 for a typed Ctrl-C.

## C. Medium priority — make profile errors consistent and readable

- **Missing path.** Import `ports: ["::3000"]` and accept the unchanged text. The error includes the profile path and ends in `; saved`. Then `masen true` reports the cause without the path. I saw the same with a reserved environment name and a duplicate mount. [Load](../internal/profile/load.go#L46) adds the path to decoding errors, while [main](../internal/hostrun/hostrun.go#L134) passes later check errors straight through. Include the path exactly once for profile errors. Keep CLI errors distinct.
- **Several errors on one line.** Two unknown top-level fields produced both messages, literal `\x0a` separators and the Go name `profile.Profile`. Report the first YAML issue with its line and field. Handle structured YAML errors before escaping terminal output.
- **Piped input.** With `printf 'y\n' | VISUAL=/bin/true masen --import ./bad.yaml.tmpl` the prompt and error share a line. Ensure [askLine](../internal/hostrun/session.go#L64) leaves the next message at the start of a line when there is no terminal echo. Treat `masen:` as a hint in the manual. A child can also print it and exit 125.

**Verify** with one test that imports, launches, repairs and launches again. Compare the full diagnostic across save and run, allowing only the saved suffix. The existing first-error tests compare individual substrings. Cover piped yes, decline and EOF.

## D. Medium priority — correct the manual and examples

| Where | Correction and check |
|---|---|
| [Ports](../manual/ports.md#L3) | Following both examples gives exit 125 because the profile and CLI both reserve host port 3000. Put only `"8080:3000"` in the profile and keep `--port 3000`, or mark the examples as alternatives. Uniqueness is by host port alone. I also confirmed that IPv4 and IPv6 entries sharing 8080 conflict. Test the combined example. |
| [Exit codes](../manual/exit-codes.md#L11), [editing](../manual/import-edit.md#L138) and [README](../README.md#L100) | Replace “0 after a save” with one shared outcome table. A valid save, unchanged edit (even of invalid text) and declined unchanged import return 0. Saved invalid text, a published profile with failed directory sync and a failed save all return 125. Say where the text is for each. Link to the table from the other pages. |
| [README](../README.md#L70) and [mounts](../manual/mounts.md#L20) | The minimal profile grants no **additional** access. The project including `.git` remains writable by default. Distinguish writes by the program from profile management. Import creates a profile and edit replaces one. |
| [Installation](../manual/install.md#L6) | The overlay version check applies to directories. Regular files use `--bind-data`. An installed binary outside the project and writable mounts can sandbox its own source checkout. |
| [Moving profiles](../manual/profiles.md#L11), [recipes](../manual/recipes.md#L63) and [imports](../manual/import-edit.md#L7) | Expansion happens once. Moving a profile and changing the header leaves old absolute paths and session directories. Recommend reimporting or reviewing all expanded values. Use template variables for the Claude directory, UID and Wayland socket in importable examples. Label local and URL imports as alternatives since the second import would refuse an existing profile. |

## E. Simplify profile preparation

Production Go in `cmd` and `internal` grew by 139 lines including comments. [menu.go](../internal/menu/menu.go) accounts for 166 added lines net. The rest shrank by 27. Keep the terminal handling. Concentrate further simplification on how a profile becomes a launch configuration.

On a launch, [Profile.validate](../internal/profile/profile.go#L69) parses each allow entry, [checkProfile](../internal/hostrun/checks.go#L80) parses it again through `spec.Check` and [Build](../internal/spec/build.go#L29) parses it a third time. Profile mounts are converted and their destination paths expanded twice. A future rule change has to account for all three stages.

1. Start small. `profile` already imports `spec`. Consider defining `Mounts` as `[]spec.MountEntry` with its existing YAML decoder. Remove the parallel `profile.Mount` shape and [specMounts](../internal/hostrun/hostrun.go#L196) conversion. Preserve order, duplicate detection, default `ro` and line numbers.
2. Have save and run share a preparation step that returns usable parsed values. Pass those values into launch, then merge CLI entries with origin-aware duplicate checks. Preserve which profile error appears first, before menu selection. Keep the final checks on physical writable sources, CLI mounts, symlinks, devices and executable locations.
3. Exercise the same profile rules in [manual example tests](../internal/profile/manual_examples_test.go#L38). Their [helper](../internal/profile/starter_template_test.go#L47) calls `Parse` and `spec.Check`, which miss duplicate expanded paths and refused mounts. Verify it rejects `x` plus `./x` and a mount at `/proc` with a temporary home and project. The real tools need not be installed.

## F. Small cleanup tasks

I found no further clear candidates for deleting entire production functions. Keep methods called through Go interfaces, including `editFlag.IsBoolFlag` and `SyncError.Unwrap`.

- [Editing session](../internal/hostrun/session.go#L82) — The retry loop is gone. `runEditor` returns either success with `proceed` or a nonzero code with `finish`. Return just the code. Keep the distinction between an unchanged edit and deliberately saving an empty file in `readResult`. Remove references to the editing loop and “next editor run”. `CheckSize` now reports oversized edits.
- **Comments** — [checkProfile](../internal/hostrun/checks.go#L75) says it needs no host files, though [CheckOverlap](../internal/profile/overlap.go#L15) inspects symlinks. [Profile](../internal/profile/profile.go#L26) still needs port and reserved-name checks after decoding. [Relay](../internal/term/relay.go#L8) should describe how `Stop` restores the terminal. Limit the [overwrite warning](../internal/profile/edit.go#L49) to existing profiles. A racing creation can fail with a conflict through `Link`.
- [Menu tests](../internal/menu/menu_test.go#L36) — The wake and lone-Esc tests leave writer goroutines and pipe descriptors alive for an hour or until process exit. Signal the writer to stop and join it during cleanup. Test `parseKey` directly on partial and completed sequences. A timed gap between writes cannot guarantee separate reads.
- **Large unchanged imports** — A 1 MiB comment-only template grew past the limit when the header was added. With an unchanged editor copy and `n` on stdin, the command skipped the prompt, exited 125 and kept the oversized draft. [readCopy](../internal/hostrun/session.go#L311) truncates the comparison buffer at 1 MiB plus one byte. Check size explicitly before comparing, document the exception to the prompt and test that the full draft remains available.
- [Missing directory hint](../internal/spec/build.go#L252) — `masen --mount 'missing files/:ro' true` suggests an unquoted `mkdir -p` command that would create two paths. A plain suggestion to create the directory avoids shell quoting entirely.

## Verification baseline

Linux arm64, Go 1.27.5, bubblewrap 0.12.0. Formatting, all three vet modes, static Linux arm64 and amd64 builds, and the following tests passed.

```sh
go test -count=1 ./...
go test -count=1 -tags integration ./internal/...
go test -count=1 -tags e2e -v ./e2e/...
go test -count=20 ./internal/menu
```

The end-to-end suite ran with real bubblewrap. 66 top-level tests passed. Two `TestRefOwnership` subtests skipped because the account could not change file or folder ownership.

In temporary homes and projects I ran `masen true`, `masen --mount .:ro ls`, minimal import, plain and named `hello`, unchanged edit, repair of invalid text and a child returning 125. On a pseudo-terminal both split arrow encodings selected the second entry and normal signal handling restored the terminal. Race detection, vulnerability scanning, desktop sessions and third-party agent compatibility were outside this review.
