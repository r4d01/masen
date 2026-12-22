# masen feedback

Reviewed `main` at `298abcf` on 2026-12-22. The [previous review and responses](https://github.com/r4d01/masen/blob/298abcf0c35f552d3a420abb8630f9c0c1172f88/docs/FEEDBACK.md) remain in Git.

**Fix mount paths first.** A mount can give the program a different file from the one the user named. Next, fix terminal cleanup for background jobs. Both issues affect ordinary CLI use.

## Actions taken

This section and each paragraph that starts with **Action taken** are answers to the review. The other text is the original review, and its links and line numbers refer to `298abcf`. All changes are in the feature `review-fixes-3` (merge `4ef985e`).

| Section | Result |
| --- | --- |
| Previous feedback | Done: README feature list and exit codes 126 and 127 |
| 1. Mount paths | Done, with one more refusal for links before `..` |
| 2. Background jobs | Done |
| 3. File overlays | Done |
| 4. Import encodings | Done |
| 5. Test port | Done |

## Previous feedback

**Action taken:** the README feature list has the suggested text. The manual explains that a search on `PATH` skips a file without execute permission (127), and that an explicit path to it gives 126.

All eight original cases are addressed. The changes keep the existing package boundaries. I found no dead production code in the changes.

| Items | What I checked |
| --- | --- |
| 1 and 6. Imports | UTF-8 files with a byte order mark kept `ro` and the entrypoint across all six line endings. Relative and absolute paths through `link/..` copied the correct project. |
| 2. File saves | The manual, starter and recipe explain the limit on replacing a mounted file by rename. |
| 3 and 4. Tests and cleanup | The isolated write test and full coverage run passed. Preview and launch share the summary. Starter tests use the prepared mounts. The null cases still pass. |
| 5. Prompts | With piped stdin, opening `/dev/tty` failed immediately with `ENXIO`. With terminal stdin, the prompt accepted hidden input and masen restored the terminal. |
| 7. Menu | I sent Enter and the first line in one write. The program received that line in all three runs. |
| 8. Exit codes | An executable script with a missing interpreter returned 126. A missing command returned 127. |

Keep the new [terminal policy](../manual/exit-codes.md#terminal-sessions). It removes the wait for input and preserves Ctrl-C in pipelines. Update the [README feature list](../README.md#L15) to make the change visible.

> Masen forwards signals and returns the program's exit code. For interactive prompts, keep stdin connected to a terminal.

Clarify [exit code 126](../manual/exit-codes.md#codes) too. I put the project directory first on `PATH` and created a non-executable file named `plain`. The [lookup](../internal/sandboxinit/sandboxinit.go#L158) skipped it for `masen plain` (127). The explicit path `masen ./plain` gave 126. Keep the lookup and explain the difference.

> A search on `PATH` skips files without execute permission. If no executable matches, masen returns 127. An explicit path to a file without execute permission gives 126.

## 1. High priority — check mount paths before removing components

**Action taken:** done as suggested. A merge of two entries keeps each spelling of the path, and masen checks each one. The error names the spelling that is wrong.

The link checks now also use the links before `..`. So masen refuses `link/../x` if `link` is in a writable directory, even if the target is correct. The program can change such a link. The changelog marks the new refusals as breaking.

I created sibling directories `left`, `right` and `project`. The link `left/link` pointed to `../right/sub`. The files `left/notes` and `right/notes` contained `LEFT` and `RIGHT`. From `project` I ran these commands.

```sh
cat ../left/link/../notes
masen --inspect --mount ../left/link/../notes:ro
masen --mount ../left/link/../notes:ro cat ../left/notes
```

The host read `RIGHT`. The preview listed `left/notes`, and the sandbox read `LEFT`. Absolute paths, `~/` paths and YAML mounts gave the same result. The preview accurately described the wrong choice. Use the direct path `../right/notes` until this is fixed.

[expand](../internal/spec/paths.go#L12) cleans the path before [Build](../internal/spec/build.go#L73) checks it. This removes `link/..`. It also lets `../left/missing/../notes` succeed when `missing` does not exist. A trailing slash on a regular file also succeeds.

**Suggested fix**

- Keep the absolute spelling before cleaning. For example, use `cwd + "/" + p` for a relative path. Keep the clean destination for conflict checks.
- Walk the original components in [resolve](../internal/spec/symlink.go#L46). Reject a non-directory when more components follow, including a trailing slash. Keep the link checks.
- For paths with `..`, compare the original and cleaned targets. Refuse a mismatch with `mount "PATH" changes target after cleaning. Use the direct path`. Check each spelling before discarding duplicates.
- Cover CLI and YAML in [filesystem tests](../e2e/filesystem_test.go#L237). Require exit 125 for ambiguous paths in preview and launch. Keep `../right/sub/../notes` working when `sub` is a real directory.

A temporary build rejected the ambiguous and invalid paths. Direct paths and real parent directories worked. The `spec` and `bwrap` tests passed.

## 2. High priority — let background jobs finish

**Action taken:** done as suggested. The end-to-end test runs masen in a background process group and uses `waitpid` with `WUNTRACED`. The manual gives the rule for queued input and late terminal replies.

With job control enabled, run `masen true </dev/null &` and check `jobs`. Keep stdout and stderr on the terminal.

I reproduced this setup on a pseudo-terminal with a separate background process group. The command finished, but masen stopped on `SIGTTOU`. Moving it to the foreground let it exit 0. In a foreground run, masen also discarded a line waiting for the next terminal reader.

[Relay.stop](../internal/term/relay.go#L242) flushes host input even when masen uses the terminal only for output. Limit the flush to the terminal that supplied input.

```go
if r.in != nil {
	_ = unix.IoctlSetInt(int(r.in.Fd()), unix.TCFLSH, unix.TCIFLUSH)
}
```

Keep the output drain and the [interactive flush test](../internal/term/term_integration_test.go#L170). Document that an output-only session leaves queued input, including late terminal replies, for the next reader.

Add a background case beside [the pipeline test](../e2e/process_test.go#L578). Use `waitpid` with `WUNTRACED` to detect a stop. Require a normal exit without a foreground handoff. A temporary build with the guard passed both manual cases and the terminal integration tests.

## 3. Medium priority — keep executable scripts usable in file overlays

**Action taken:** done. The code calls `unix.Faccessat2` directly. If the check fails, the copy keeps mode `0600`. The new cases are in `TestFSOverlayFileExecutable`, and the file tests do not need directory overlay support.

I used a `0755` script named `demo` that printed a greeting.

| Command | Mode inside | Exit |
| --- | --- | --- |
| `masen --mount demo:ro ./demo` | `0755` | 0 |
| `masen --mount demo:overlay ./demo` | `0600` | 126, permission denied |
| `masen --mount .:overlay ./demo` | `0755` | 0 |

[The file branch](../internal/bwrap/bwrap.go#L140) uses `--bind-data` without a permission argument. Check execute access on the [open file](../internal/bwrap/bwrap.go#L162). For example, use `unix.Faccessat(int(f.Fd()), "", unix.X_OK, unix.AT_EMPTY_PATH|unix.AT_EACCESS)`. On success, add `--perms 0700` immediately before `--bind-data`. Otherwise keep `0600`.

With bubblewrap 0.12.0, the temporary build ran the executable copy and kept a `0644` source non-executable. Extend [TestFSMountModesFile](../e2e/filesystem_test.go#L237) with both cases. Check that the host mode and contents stay unchanged. Keep file tests independent of directory overlay support.

## 4. Medium priority — avoid saving mixed encodings on import

**Action taken:** done as suggested, with the suggested messages. The manual quotes both messages. The tests check that no editor starts and that no file is created.

A project with a UTF-16 byte order mark passed `--inspect` in both byte orders. Importing it into another directory returned 125 after saving invalid YAML. The [header code](../internal/project/import.go#L22) prepended UTF-8 bytes to UTF-16 text. A directory name containing byte `0xff` also broke an ordinary UTF-8 import.

The simplest policy is to require UTF-8 for the new header and ask users to convert UTF-16 sources. Check before opening the editor. For example, in `ImportText` use these guards.

```go
if !utf8.ValidString(physicalCwd) {
	return nil, fmt.Errorf("--import needs a UTF-8 working directory path")
}
if len(template) >= 2 {
	switch string(template[:2]) {
	case "\xff\xfe", "\xfe\xff":
		return nil, fmt.Errorf("--import needs UTF-8 text. Convert the UTF-16 source first")
	}
}
```

The guards left no destination file in all three cases. UTF-8 imports still passed. Add these cases to [import tests](../e2e/import_test.go#L267). Specify **UTF-8 byte order mark** in the [manual](../manual/import-edit.md#L23) and [changelog](../CHANGELOG.md#L19).

## 5. Low priority — remove the fixed test port

**Action taken:** done as suggested. The test passed while port 18081 was busy.

[TestEntrypointGetsItsProfiles](../internal/hostrun/hostrun_test.go#L1005) failed with `address already in use` when I held `127.0.0.1:18081`. The test only needs to check the origin of the port.

Change [the fixture](../internal/hostrun/hostrun_test.go#L971) to `ports: ["%s:3000"]`. Reuse [freeTCPPort](../internal/hostrun/hostrun_test.go#L490) in `profileProject`.

```go
e.project(t, fmt.Sprintf(profileFile, freeTCPPort(t)))
```

The hostrun integration suite passed with this change while port 18081 was busy.

## Verification

**Action taken:** formatting, vet, unit tests, integration tests, end-to-end tests and the Linux builds for amd64 and arm64 passed on `main` after the merge. The coverage run, the race detector and `govulncheck` were not run.

I used Linux arm64, Go 1.27.5 and bubblewrap 0.12.0. Formatting, all three vet checks, unit tests, coverage, integration tests and static Linux builds for amd64 and arm64 passed. All 80 top-level end-to-end tests passed. Two ownership subtests skipped because the account cannot change ownership.

I tested the proposed changes separately with temporary Go overlays. The checkout has no implementation or test changes. I did not run the race detector, `govulncheck`, GUI applications or live logins.
