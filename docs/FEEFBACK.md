# masen review and change plan

Reviewed `db9765f` on 2026-12-18. This is a task list for future changes. Assign one numbered section at a time. Coordinate tasks 2 and 5 in spec, and tasks 3, 4 and 9 in the README. Paths and line numbers refer to the reviewed revision.

**Start with the terminal bug, then make profile validation consistent.** The biggest simplification is to give each rule one implementation. There is little completely unused code. Most excess comes from checking the same input several ways, carrying data only tests inspect, and repeating the manual in the README.

| Area | Assessment | Main obstacle |
|---|---|---|
| First run | Fair | Installation has a placeholder, and the simplest working example is buried. |
| Daily use | Good for configured projects | Direct commands and named entrypoints are convenient. The menu can cancel on an arrow key or leave the terminal unusable. |
| Profile setup and recovery | Mixed | The editor, retry and conflict copy are useful. A successful save can still leave an unusable profile. |
| Scripts | Good with caveats | Clean stdout and explicit entrypoints help. Exit 125 is ambiguous and a noninteractive user cannot see available names in the error. |
| Maintainability | Good foundations | Small packages and substantial tests make incremental changes practical. Policy is spread across too many places. |

These are judgments from code review and hands-on CLI checks, without a user study. The target user is a Linux developer who wants to understand what each run grants.

## Fix observable problems first

### 1. Restore the terminal on interruption and handle fragmented keys

**Reproduced** in [menu.go](../internal/menu/menu.go#L31) with two entrypoints on a pseudo-terminal. After the menu drew, sending the process `SIGTERM` left the terminal in raw mode. Esc alone restored it. Sending the bytes for Down in two writes, Esc then `[B` 15 ms later, cancelled with exit 125. The remaining bytes arrived after the menu exited.

- Arrange interruption handling before switching to raw mode. Wake the input loop, clear the menu, restore the terminal, then finish handling the signal. Avoid leaving a reader consuming the next program's input.
- Decode arrows across reads with a bounded wait to distinguish a lone Esc. Preserve both supported arrow encodings. Show “↑/↓ move · Enter run · Esc cancel” in the footer. The current footer only explains editing.
- **Verify** with a chunked reader and a subprocess on a pseudo-terminal. Compare terminal settings before and after Enter, Esc, Ctrl-C, EOF, TERM and HUP. Test narrow screens and wide characters too. `cut` counts runes, which can occupy multiple columns, and `draw` ignores terminal height.

### 2. Use the project folder when checking a save

[session.checkText](../internal/hostrun/session.go#L196) already knows the physical folder. [spec.Check](../internal/spec/check.go#L25) receives only home and keeps separate relative and absolute maps. [Build](../internal/spec/build.go#L36) expands both against the project.

- **Reproduced** a successful import with `x: ro` and the absolute path to the same `x` set to `rw`. The next run refused the duplicate. Import from a temporary home's `.config` also succeeded, then every run refused overlap with the profile directory.
- Extract the path expansion, refusal and duplicate checks from `Build`. Use the same function for save and run, including origin information for CLI conflicts. Check project overlap before importing a template. Keep `--edit` usable for repairing invalid content.
- **Verify** both cases fail before a new profile is written. Update the intentional relative/absolute distinction in `spec/check_test.go` and the manual. Keep host-dependent checks such as existence, symlinks, device types, writable sources and executables at launch. A user should still be able to prepare a profile before installing a tool.

### 3. Make malformed commands and ports fail consistently

| Observed during import | Where | Recommended behavior |
|---|---|---|
| `command: [""]` and `command: [echo, "\0"]` saved | [decodeEntrypoint](../internal/profile/entrypoints.go#L48) | Reject an empty executable and NUL in any argument. Identify the YAML line. Preserve empty subsequent arguments and literal command arguments. |
| `127.0.0.1:3000` and `[::1]:3000` failed with different guidance | [ports.go](../internal/spec/ports.go#L63) | List the three valid forms explicitly, `PORT`, `HOSTPORT:PORT` and `ADDRESS:HOSTPORT:PORT`. Show the full correction for either IP family. |
| `::3000`, `127.0.0.1]:8080:3000` and `[[::1]:8080:3000` saved | `splitPort`, `parsePortAddr` | Reject empty address components in the three-part form and require exactly one bracket pair for IPv6. `strings.Trim` masks malformed delimiters. |

**Verify** the same cases in profile load, edit/import and CLI port parsing where applicable. Keep loopback as the default. Keep rejecting a repeated host port even on different addresses, as covered by `TestPortsOrderAndDuplicates`. Update help, examples, template comments and error assertions together.

### 4. Make first use and recovery easier

- **Starter** — I imported [starter.yaml.tmpl](../templates/starter.yaml.tmpl) unchanged in a temporary home without the listed tools. Both `masen true` and `masen --entrypoint claude` then failed at the missing Claude installation. Every entrypoint shares every mount, environment grant and allowed host, including the other tools' credentials and desktop socket. Put that fact before the import example. Lead with a minimal, credential-free example. Keep the combined starter as an explicit advanced choice.
- **Errors** — [chooseProgram](../internal/hostrun/hostrun.go#L187) reports an unknown name “in the profile” even when none exists. Distinguish missing profile, empty list and unknown name. List a bounded number of available names for unknown names and noninteractive selection. In the summary, identify a selected entrypoint by name without printing command arguments or environment values.
- **Mount hints** — `--mount .env:rww` is a literal path and the error suggests creating a directory. Preserve legal colons in filenames. When lookup fails, mention the recognized suffixes and suggest `masen --edit` for profile entries. Avoid suggesting `mkdir -p` for missing files, sockets and devices.
- **Verify** a new user can run `masen true` from a project without a profile, import a minimal template, run by name, and recover from a misspelling using only help and stderr. Keep the warning and full access summary visible.

## Simplify the implementation

### 5. Give validation one owner

[profile.validate](../internal/profile/profile.go#L85) and [spec](../internal/spec/allow.go#L26) both parse allow entries, check environment names and recognize mount modes. They disagree. `a..b` passes the profile regex and fails in spec. `a:080` fails in profile while spec accepts the digits. Today both layers run, so simply removing either check changes accepted inputs.

1. Write a table of currently accepted and refused cases, including bracketed IPv6, zones, leading zeros, host punctuation, empty modes and reserved environment names.
2. Keep strict YAML shape, ordering, duplicates and line numbers in `profile`. Use one implementation in `spec` for the value rules shared by save and launch. Keep the dependency one-way from `profile` to `spec`. Reuse the mount conversion at the boundary. Preserve the current combined restrictions and actionable errors.
3. Keep request matching in the proxy, including the different default ports for HTTP and CONNECT. Run the existing proxy and profile suites. Do not move DNS or filesystem work into YAML decoding.

### 6. Remove small amounts of dead code and test-only state

These are call-site findings for the current tree. Remove one group at a time and retain tests of user-visible behavior.

| Candidate | Evidence and action |
|---|---|
| `spec.AllowList.Match` | Only `TestAllowListMatch` calls it. Remove the method and keep the invalid-list case. Production uses `proxy.match` with method-specific rules and `AllowEntry.Matches`. |
| `spec.EnvVar.From`, `EnvSource` and its constants | Only `env_test.go` reads the provenance. Keep tests for allowed names, values, sorting, deduplication and unset names. |
| `profile.Original.mode` | Only `TestReadForEditResults` reads this copy. Save uses the freshly checked `cur.mode`. Preserve `checked.mode` and `TestSaveExistingKeepsMode`. |
| Nonempty `rootFS.root` in [fs.go](../internal/spec/fs.go) | Only fixtures set it. Move the virtual root and its extra symlink walker into a `_test.go` implementation of `fsys`. Preserve production glob behavior and the real filesystem smoke test. |
| `control.Sandbox.send(kind)` | Its only caller passes `msgConn`. Inline into `SendConn` and keep descriptor ownership and error cleanup intact. |

Keep `editFlag.IsBoolFlag` while the custom flag exists. Go's flag package invokes it implicitly. Keep the separate copy-error behavior in `pipe.Join` and proxy CONNECT, and the different missing-path behavior of profile overlap and mount resolution.

### 7. Reduce bookkeeping in the busiest functions

- [flags.go](../internal/hostrun/flags.go) has five custom flag types. Start with `FlagSet.Func` for repeated mounts and ports. Replace the visited-name map with `fs.NFlag()` while preserving the explicit repeat count for import. Keep tests for option order, `--edit=false`, missing arguments, help and forwarding everything after the program.
- [build.go](../internal/spec/build.go) keeps `entries`, `infos`, `allLinks` and `mounts` aligned by index. Group each resolved mount with its metadata and links. Collect all writable roots before checking any link. Preserve error order, replacement rules, self-binds and parent-first ordering.
- [checks.go](../internal/hostrun/checks.go#L41) adds the project in `rwPaths`, again via the default writable mount and again in `checkExecutable`. `CheckOverlap` also checks it separately. Pass the project once plus distinct additional writable sources. Keep the project protected even with `.:ro` or `.:overlay`.
- [run.go](../internal/hostrun/run.go#L63) defers `relay.Restore`, but a control listener setup failure skips `relay.Stop`, which also stops copiers and closes descriptors. Defer the idempotent `Stop` immediately after successful start. Keep the explicit stop before printing refusals. Align signal registration with entry into raw mode. Clarify that `forward.Listen(nil)` returns a live, empty forwarder despite the `runConfig` comment.

### 8. Clarify profile saving and failure recovery

[save](../internal/profile/edit.go#L56) mixes folder creation, rechecks, conflict detection, temporary writes, publication and directory sync. The explicit `checkFolders` immediately before `readChecked` repeats its first operation. Preserve the checks before creation and after it. Share the checked read used by `load` and `readForEdit` while keeping invalid YAML editable.

Separate the write from publication. A directory open or sync error **after** rename/link can report failure with the new file already visible. The current comment promises too much. A concurrent change after the final comparison can also be overwritten by rename. Document the actual conflict window. Test failures before and after publication and report whether the new file is in place. Keep conflict copies, permissions, no-follow checks and exclusive creation.

## Documentation and tests

### 9. Turn the README into a short starting guide

The [README](../README.md) is 683 lines and about 9,300 words. It already covers entrypoints and ports. The problem is finding a working path through repeated explanations and error transcripts. Aim for roughly 100–150 lines.

1. Lead with the purpose, Linux prerequisites and a short warning about project writes, including `.git`. Move the quotation and name history to the end or omit them.
2. Replace `<repository-url>` with `https://github.com/r4d01/masen.git`, create `~/.local/bin`, check PATH and explicitly change to a project directory before the smoke test. Explain that the executable must live outside writable project paths. An installed binary can sandbox its source checkout.
3. Show `masen true`, `masen --mount .:ro ls` and what to look for in the summary. Follow with one copyable template containing just a named `[echo, hello]` command. Show import, the unchanged-template prompt, plain `masen`, named launch and edit. Explain that flags precede the program and the summary does not pause for approval.
4. Link to a user reference, tool recipes and the complete threat model. Keep these separate from agent planning files. Keep important risks next to examples that grant access. Move release builds, long error catalogs, signal details and the full summary transcript out of the quick start.

### README corrections to include in task 9

| README lines | Correction |
|---|---|
| 85–87, 392–405 | Help goes to stdout. Declining an unchanged import exits 0. Declining a retry after validation fails exits 125. A program can itself exit 125, so status alone cannot identify a masen failure. Add 125 to `TestExitCodesAfterStarted`. |
| 414–451, 485 | Import creates a profile and edit replaces it. Include `ports` in the schema. Empty and comment-only profiles are accepted by `TestEmptyProfiles`. The `env` section holds names, but entrypoint arguments can store literal values. Tell users to keep secrets out of commands. |
| 36, 495 | The version check in `bwrap.NeedsOverlay` applies to directory overlays. A regular file uses `--bind-data`. Distinguish recommended prerequisites from checks the CLI performs. |
| 530, 542–596 | Use `"~": ro` for the whole home, with an explicit warning about the files this exposes. Literal `$HOME` is not expanded in a profile. Correct the port syntax and uniqueness rule from task 3. |
| 606, 631–655 | Qualify the claim about other names sharing an IP. The proxy checks the CONNECT destination. The existing domain-fronting limitation belongs beside that explanation. |

**Change the documentation test in the same patch.** [starter_template_test.go](../internal/profile/starter_template_test.go#L65) searches for four bold README labels and the next YAML fence, then compares lines including commented alternatives. Keep the starter as the canonical complete example. Test its expanded permissions, commands, variables and disabled ports. Parse the published minimal example and any standalone recipes. Remove checks for exact prose, comment order and the documentation lookup helper when obsolete.

### 10. Remove misleading comments and make tests independent

- [profile/load.go](../internal/profile/load.go#L61) still instructs a future “feature 033” to reuse the reader. Both callers exist. Keep the rationale for nonblocking open, identity checks and limits. [profile/import.go](../internal/profile/import.go#L3) has a second, detached `ImportText` introduction.
- [control/wire.go](../internal/control/wire.go#L4) says only signals have payloads. Inbound messages also carry a port. Keep the packet table. [sandboxinit.go](../internal/sandboxinit/sandboxinit.go#L91) confuses the outbound proxy relay with inbound published ports.
- [spec/check.go](../internal/spec/check.go#L22) assigns overlap and executable checks to `Build`. They run in `hostrun.main`. [types.go](../internal/spec/types.go#L68) says `MountEntry` gets an origin, which belongs to the resolved entry. Remove narration that repeats obvious field assignments. Preserve comments explaining ordering, ownership, signal timing and half-close behavior.
- [TestRunStubsReturn125](../cmd/masen/main_test.go) calls real roles and can consult the developer's profile for the test directory. Use a temporary home and project. In [hostrun_test.go](../internal/hostrun/hostrun_test.go#L451), avoid binding fixed host port 3000 in `TestPortsReachRun` and `TestEntrypointByName`. Keep 3000 as the sandbox port. Close `c.Files` in the fake run callback, which takes ownership like the real runner.
- The [Makefile](../Makefile) makes default builds and installs depend on the race detector despite the documented arm64 limitation. Separate ordinary tests from the CI race target and align the build flags with the documented static build.

## Verification baseline

Go 1.27.5 and bubblewrap 0.12.0 on Linux arm64. Formatting was clean. Unit tests, integration tests, all three vet modes and the end-to-end suite passed. Socket and bubblewrap tests ran outside the restricted review environment.

```sh
test -z "$(gofmt -l .)"
go vet ./...
go vet -tags integration ./...
go vet -tags e2e ./...
go test -count=1 ./...
go test -count=1 -tags integration ./internal/...
go test -tags e2e -count=1 -v ./e2e/...
```

The end-to-end suite passed with real bubblewrap in 61.4 seconds. It covered filesystem isolation, overlays, devices, network restrictions, port forwarding, process handling and profile workflows. Only the two `TestRefOwnership` subtests skipped because the account could not change file or directory ownership.

I also verified the proposed quick start with a temporary home and project. `masen true` and `masen --mount .:ro ls` worked without a profile. After importing a minimal template, both `masen` and `masen --entrypoint hello` printed `hello`. A sandboxed shell printed a marker and exited 125, and masen returned 125.

The earlier menu checks used a pseudo-terminal and an inert stand-in for `bwrap` before launch. The end-to-end suite does not exercise interactive menu interruption or fragmented keys. The CI race job, desktop behavior and third-party agent compatibility remain unverified in this review.
