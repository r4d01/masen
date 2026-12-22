# masen feedback

Reviewed `main` at `e4a6761` on 2026-12-22. The [previous review and responses](https://github.com/r4d01/masen/blob/e4a67616aef4bd9a13041a844b0a4961b2ec020e/docs/FEEDBACK.md) remain in Git.

**All five previous cases passed.** The most useful next changes are to handle unknown terminal sizes and finish non-interactive commands promptly. I also found an issue with path validation and a test that depends on the caller's home directory.

## Actions taken

This section and each paragraph that starts with **Action taken** are answers to the review. The other text is the original review, and its links and line numbers refer to `e4a6761`. All changes are in the feature `review-fixes-4` (merge `2904131`).

| Section | Result |
| --- | --- |
| 1. Zero terminal rows | Done |
| 2. Redirected stdin | Done |
| 3. Search permission | Done |
| 4. Background job test | Done |
| 5. Missing profile mount | Done, with a different ending for paths that end in `/` |
| 6. Unused helper and comments | Done |

## Previous feedback

| Area | Result |
| --- | --- |
| Mount paths | Preview and launch refused the ambiguous symlink path. The tests also cover both orders of duplicate entries. A real directory before `..` worked. |
| Background jobs | The job exited 0 without `SIGTTOU`. With redirected stdin, the next terminal reader received the queued line. |
| File overlays | A `0755` script ran as `0700`. A `0644` file stayed non-executable as `0600`. The host files stayed unchanged. |
| Imports | Both UTF-16 byte orders and an invalid UTF-8 directory name gave 125 and created no project file. UTF-8 imports kept `ro` and the entrypoint across six line endings. |
| Test port | `TestEntrypointGetsItsProfiles` passed while a local listener held port 18081. |

The README quick start printed `hello`. I also tested a project with spaces in its path, a hidden file and two profiles. Each preview matched its launch. Only the `rw` profile changed the host file.

## 1. Treat zero terminal rows as an unknown height

**Action taken:** done as suggested. `TestHeightBoundary` has the case for zero rows.

**Medium priority.** On a new pseudo-terminal with two entrypoints, plain `masen` exited 125 with “the entrypoint menu does not fit the terminal”. The terminal reported zero rows. The workaround is `masen --entrypoint NAME`.

[Choose](../internal/menu/menu.go#L75) handles a failed size query and a zero width. A successful query with zero height still triggers the height limit. Apply the limit only when the height is known.

```go
if h > 0 && len(items)+1 > h-1 {
	return 0, ErrDoesNotFit
}
```

Add `{0, true}` to [TestHeightBoundary](../internal/menu/menu_test.go#L271). Check that Down and Enter select the second entry and that the terminal settings return to their original values.

| Rows × columns | Current | Temporary fix |
| --- | --- | --- |
| 0 × 0 and 0 × 80 | Exit 125 | Second entry ran |
| 2 × 80 | Exit 125 | Exit 125 |
| 24 × 0 and 24 × 80 | Second entry ran | Second entry ran |

## 2. Avoid the extra wait and carriage return with redirected stdin

**Action taken:** done as suggested. The queued input test checks the exact output bytes and the settings of the host terminal. It writes the time of `Stop` to the test log and has no time limit.

**Medium priority.** Run `masen echo LINE42 </dev/null` with stdout and stderr on a pseudo-terminal. I measured from the arrival of `LINE42` to observed process exit. Each result is the median of five runs with a 5 ms polling interval.

| Session | Current output | Current wait | Temporary fix |
| --- | --- | --- | --- |
| Redirected stdin | `LINE42\r\r\n` | 107 ms | `LINE42\r\n`, 5 ms |
| Terminal stdin | `LINE42\r\n` | 107 ms | `LINE42\r\n`, 107 ms |

[Relay.stop](../internal/term/relay.go#L239) now skips the input flush for output-only sessions. It still waits for late replies that it will leave in the queue. Keep the read deadline and wait for `outDone`. Move only the remaining sleep into the existing input branch.

```go
if r.in != nil {
	if d := settleTime - time.Since(start); d > 0 {
		time.Sleep(d)
	}
	_ = unix.IoctlSetInt(int(r.in.Fd()), unix.TCFLSH, unix.TCIFLUSH)
}
```

Both the pseudo-terminal and the host terminal convert the newline. In [Start](../internal/term/relay.go#L78), when `!inTTY`, clear `unix.ONLCR` on the new slave with `settings.Oflag &^= unix.ONLCR`. Use `unix.IoctlGetTermios` and `unix.IoctlSetTermios`. Close the pair on failure. Leave the host settings alone.

Extend [the queued input test](../internal/term/term_integration_test.go#L333) to check the exact output bytes before sending the queued line. Keep timing as a local measurement. Avoid a strict time limit in CI.

## 3. Check directory search permission before processing `.` and `..`

**Action taken:** done as suggested. masen now also refuses `../sub/.`, as the system does. `../sub/` still works. The manual gives the rule, and the changelog adds it to the breaking entry for mount paths.

**Medium priority.** As a regular user, create sibling directories `project` and `sub` and a file `notes` beside them. Set `sub` to mode `0600`. Run these commands from `project`.

```sh
stat ../sub/../notes
masen --inspect --mount ../sub/../notes:ro
masen --mount ../sub/../notes:ro cat ../notes
```

Linux returned `permission denied` for the first command. Both masen commands succeeded. The file was already readable through `../notes`. The discrepancy concerns validation of the requested path.

[resolve](../internal/spec/symlink.go#L66) checks the directory type, then removes `..` without asking the kernel to search that directory. Keep empty components separate. Use the literal `/.` suffix so `path.Join` cannot remove it.

```go
case "":
	continue
case ".", "..":
	if _, err := f.Lstat(resolved + "/."); err != nil {
		return "", nil, nil, err
	}
	if c.name == ".." {
		resolved = path.Dir(resolved)
	}
	continue
```

The temporary build returned 125 for the inaccessible path. The direct path still worked. Restoring `0700` made both paths work. Add these cases to [the mount tests](../e2e/mount_paths_test.go#L102). Skip the refusal check if the test account can search the directory.

## 4. Isolate the background job test

**Action taken:** done as suggested. With a group-writable `.config` directory, the old test failed with 125 and the new test passed. No automated test covers this case.

**Medium priority for test reliability.** [The helper](../e2e/process_test.go#L642) runs masen in the checkout with the caller's environment. With a temporary home and a group-writable `.config` directory, `TestProcBackgroundJobFinishes` failed with 125 before `echo` ran.

Use [newEnv](../e2e/harness_test.go#L72) inside the helper. Keep its process group, terminal output and wait logic.

```go
e := newEnv(t)
cmd := exec.Command(bin, "echo", "from-background")
cmd.Dir = e.WorkDir
cmd.Env = []string{"HOME=" + e.Home, "PATH=" + os.Getenv("PATH"), "NO_COLOR=1"}
```

The helper also re-enters [testMain](../e2e/harness_test.go#L35) and builds another binary. The parent already supplied `bin`. At the start of `testMain`, use `if os.Getenv(backgroundHelperEnv) != "" { return m.Run() }` to skip the second build.

The isolated test passed with the same caller settings. Its time in the full suite fell from 1.73 s to 0.04 s on this machine.

## 5. Name the profile when a mount is missing

**Action taken:** done, with the suggested message and one addition. A profile path that ends in `/` gets `Create the directory or update the profile with masen --edit`. The Claude session path in the starter and in the recipe now ends in `/`, so its error tells the user to create the directory.

If two sources write the same missing path, the error names only the first source. Other mount errors, such as "is not a directory", still do not name the profile.

**Usability.** I imported the starter into an empty home. `masen true` worked. The preview for `vscode` reported a missing Wayland socket and suggested `create it`. Creating a regular file there cannot start a Wayland session. A user with several profiles also needs to know which one to edit.

In [resolveSpelling](../internal/spec/build.go#L169), use `sp.Origin` for a missing profile mount. Keep the existing command-line hint. I checked this example in a temporary build.

```text
masen: profile vscode: mount "/run/user/1000/wayland-0": /run/user/1000/wayland-0 does not exist. Check the path or update the profile with masen --edit
```

Quote the message in [Missing paths](../manual/mounts.md#L70). Test a missing path from the second profile in a `use` list. Check the profile name in both preview and launch. Keep the test independent of an installed desktop.

## 6. Remove the unused path helper and stale comments

**Action taken:** done as suggested. `TestResolveMountsPaths` replaces `TestExpand`.

**Low priority.** [expand](../internal/spec/paths.go#L30) has only test callers. Production now uses `absolute` and `path.Clean` in [resolveMounts](../internal/spec/paths.go#L109).

- Replace [TestExpand](../internal/spec/build_test.go#L176) with a table that calls `resolveMounts`. For `~/x/../y`, check both `Spellings[0].Abs == "/home/u/x/../y"` and `Dest == "/home/u/y"`.
- Give [TestReplacedDefaults](../internal/spec/build_test.go#L462) an explicit expected destination for each row. Then delete `expand`.
- Change [the host field comment](../internal/term/relay.go#L34) to `terminal for window size`. The flush now uses `r.in`.
- Remove [the test naming comment](../e2e/mount_paths_test.go#L11). The helper names already show the prefix.

## Verification

**Action taken:** formatting, vet, unit tests, integration tests, end-to-end tests and the Linux builds for amd64 and arm64 passed on `main` after the merge. `govulncheck` passed on the feature branch before the merge. It has one finding in a required module, but masen does not call that code. The coverage run and the race detector were not run.

I used Linux arm64, Go 1.27.5 and bubblewrap 0.12.0. Formatting, all three vet checks, unit tests, coverage, integration tests and static Linux builds for amd64 and arm64 passed.

I tested the suggestions from all six sections together in a temporary Go overlay. Integration tests passed, including the replacement tests for `expand`. The checkout and the temporary build each passed 90 top-level end-to-end tests. Two ownership subtests skipped because the account cannot change ownership. The background helper skipped its standalone invocation and ran through the parent test.

I did not run the race detector, `govulncheck`, GUI applications or live logins. Only this review changed in the checkout.
