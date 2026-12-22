# masen feedback

Reviewed `main` at `2ea2fe5` on 2026-12-22. The [previous review and responses](https://github.com/r4d01/masen/blob/2ea2fe5ff048749e81abcf73e69a96142194482a/docs/FEEDBACK.md) remain in Git.

**Fix the terminal prompt and both import bugs first.** With piped input, the host terminal can [display a hidden answer](#5-protect-terminal-prompts-when-stdin-is-a-pipe). A successful import can [discard settings](#1-preserve-the-project-file-when-replacing-the-import-header) or [copy another project](#6-resolve-directory-links-before-processing-parent-directories). Both imports changed the working directory from read-only to writable in my tests.

## Actions taken

This section and each paragraph that starts with **Action taken** are answers to the review. The other text is the original review, and its links and line numbers refer to `2ea2fe5`. All changes are in the feature `review-fixes-2` (merge `5464858`).

| Section | Result |
| --- | --- |
| 1. Import header | Done, with one more check of the directory name |
| 2. Mounted files | Done |
| 3. Write limit in the test | Done |
| 4. Cleanup | Done |
| 5. Terminal prompts | Done in a different way: `/dev/tty` fails immediately |
| 6. Directory links | Done |
| 7. Input after Enter | Done |
| 8. Missing interpreter | Done |

## Previous feedback

All five items are closed. I checked the following behavior.

- I followed the preview hint and added `--entrypoint hello`. The read-only mount, path containing spaces and port stayed in the preview.
- In a temporary checkout, the README test rejected an unused profile with `env: [HOME]`. It accepted a missing read-only path in an unused profile.
- Import reported `permission denied` for an inaccessible directory and created no project file.
- A direct YAML error kept its line number. An error in a merged mapping kept its cause without printing `line 0`.
- The starter lists `claude` and `vscode`. Each uses its own profile and `git`. A direct `masen true` succeeded in a clean home.

## 1. Preserve the project file when replacing the import header

**Action taken:** done as suggested. `--import` now also refuses a working directory with U+2028 or U+2029 in its path. These characters end a YAML comment, so the name of a directory could add grants to the project file.

**High priority because the command can succeed with different access.** [ImportText](../internal/project/import.go#L19) cuts at the first line feed. A carriage return alone also ends a YAML line. If the file contains no line feed, `strings.Cut` leaves the entire body empty.

I imported a project into a second directory. The source contained the standard header, `mounts: {".": ro}` and an entrypoint named `hello`. I accepted the unchanged text in the editor.

| Source format | Source preview | Import result | Destination preview |
| --- | --- | --- | --- |
| LF or CRLF | `ro`, `hello` | 0 | `ro`, `hello` |
| CR only | `ro`, `hello` | 0, only the header saved | `rw`, no entrypoints |
| UTF-8 byte order mark with LF or CRLF | `ro`, `hello` | 125, invalid text saved | YAML error |

The original stayed intact in every case. The byte order mark prevents the header match. Adding a new header moves the mark into the YAML body.

**Suggested change**

Keep a leading byte order mark at byte zero. Replace only the header text. Keep the original line ending and all subsequent bytes. For example, after the existing path check in `ImportText`, use the following logic.

```go
body, bom := strings.CutPrefix(string(template), "\uFEFF")
header := headerPrefix + physicalCwd
if bom {
	header = "\uFEFF" + header
}
if strings.HasPrefix(body, headerPrefix) {
	if i := strings.IndexAny(body, "\r\n\u0085\u2028\u2029"); i >= 0 {
		return []byte(header + body[i:]), nil
	}
	body = ""
}
return []byte(header + "\n" + body), nil
```

I checked this example in a standalone Go program. All 72 combinations of headers, byte order marks, line endings and bodies passed, including repeated imports.

Extend [TestImportText](../internal/project/import_test.go#L7) with these formats, mixed line endings and a marked template without a header. Import each result twice. Check for one header and compare the body byte for byte.

Extend [TestImportFromDir](../e2e/import_test.go#L223) with the CR-only case. Check the destination mode and entrypoint with `--inspect`. Exit status alone missed this failure.

## 2. Explain how programs can save a mounted file

**Action taken:** done. The manual has the new section "How programs save a mounted file", with the explanation and the table. The recipe has a link to it, and the starter has the suggested comment.

**Medium priority for usability.** The [starter](../templates/starter.yaml.tmpl#L29) and [Claude Code recipe](../manual/recipes.md#L80) say that `rw` keeps token refreshes. The result depends on how the application writes the file.

I tested an ordinary settings file with bubblewrap 0.12.0. I wrote directly to the file, then used `os.replace` to rename a temporary file over it.

| Mount | Direct write | Rename over the file | Host contents after exit |
| --- | --- | --- | --- |
| File, `rw` | Succeeded | `EBUSY` | Direct write |
| File, `overlay` | Succeeded | `EBUSY` | Original |
| Directory, `rw` | Succeeded | Succeeded | Replacement |
| Directory, `overlay` | Succeeded | Succeeded | Original |

This confirms the [known limitation](IDEAS.md#L20). I did not test a live token refresh. Keep the starter grants narrow. Add this explanation to [mount modes](../manual/mounts.md#L36) and link it from the recipe.

> A program can write directly to a file mounted with `rw` or `overlay`. Replacing that file by rename can fail with “Device or resource busy”. Mounting its directory allows replacement and exposes the other files in that directory.

Use `# rw keeps in-place writes. A refresh that replaces the file can fail.` in the starter.

## 3. Restore the write limit before Go writes coverage data

**Action taken:** done. The child process changes only the soft limit and restores it with `defer`. The coverage run passes.

**Medium priority for maintainability.** The regular suite passes. This command fails on Go 1.27.5.

```sh
go test -count=1 -cover -run '^TestWriteTempFailureLeavesNothing$' ./internal/project
```

[The child process](../internal/project/writetemp_test.go#L17) sets both file size limits to 256 bytes. The write test passes. Go then fails to write its coverage report and the child exits 2.

Save the original limits and change only the soft limit. Restore it in the child before the test process exits.

```go
var original syscall.Rlimit
if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &original); err != nil {
	t.Fatal(err)
}
lim := original
lim.Cur = 256
if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &lim); err != nil {
	t.Fatal(err)
}
t.Cleanup(func() {
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &original); err != nil {
		t.Error(err)
	}
})
```

I verified this change in a temporary Go test overlay. The isolated test and the full unit coverage run passed. Keep the 728-byte write and the check for partial files.

## 4. Small cleanup opportunities

**Action taken:** done. The starter tests compare `m.Dest`, not `m.Path`, because the prepared mounts hold resolved paths. The tests keep a check for a missing entrypoint, because `forEntrypoint` returns empty grants for an unknown name.

I found no clearly unused production function. Keep the current package boundaries. These changes can stay local.

### YAML checks

The pinned YAML decoder handles null values before calling `UnmarshalYAML`. There are no direct calls in the project. Remove the initial `!!null` branches in [Mounts](../internal/project/project.go#L40), [Profiles](../internal/project/profiles.go#L22) and [Entrypoints](../internal/project/entrypoints.go#L27). Keep the [individual mount mode check](../internal/project/project.go#L61). Test that `mounts: null` gives no extra mounts and `mounts: {".": null}` makes the working directory read-only.

### Summary

[Preview and launch](../internal/hostrun/hostrun.go#L189) construct the same `summary.Info` and select the same color mode. Set `info` and `color` once before the branch. Call `summary.Print(d.stderr, info, color)` at the two existing points. This preserves the order of checks and output.

### Starter tests

[grantedPaths](../internal/hostrun/starter_template_test.go#L72) still rebuilds profile selection with three nested loops. Use `prepared.forEntrypoint(name).Mounts` from `prepareProject` and compare each `m.Path`. This checks the actual merge and removes a second implementation. Guard the [profile lookup](../internal/hostrun/starter_template_test.go#L103) against `-1` so a missing profile gives a useful test failure.

## 5. Protect terminal prompts when stdin is a pipe

**Action taken:** the secret can no longer show, but the solution is not the suggested one. The program gets a controlling terminal only if stdin is a terminal. If stdin is a pipe, a file or `/dev/null`, `/dev/tty` fails immediately and the host terminal stays in its normal mode.

A prototype with raw mode from the start made the prompt work, but it broke pipelines. Ctrl-C did not stop the producer, and the terminal could stay in raw mode after `masen A | masen B`. The manual gives the costs of the solution and an alternative: `masen sh -c 'PROGRAM < data.txt'`.

**High priority.** Avoid typing secrets at terminal prompts when piping data into masen. Use terminal input for these sessions until this works.

I connected stdout and stderr to a controlling terminal and sent one line through a pipe to stdin. The program read that line, opened `/dev/tty`, disabled echo there and printed a prompt. I sent `demo-input` through the terminal. The host displayed the text. The program timed out without receiving it.

The same prompt worked with terminal stdin. It also worked with piped stdin outside masen. I used dummy text for all tests.

[Sandbox init](../internal/sandboxinit/sandboxinit.go#L76) assigns a controlling terminal even if only an output is a terminal. [The relay](../internal/term/relay.go#L83) sets raw mode and copies keystrokes only when stdin is a terminal. This breaks the [documented prompt behavior](../manual/exit-codes.md#terminal-sessions).

**Suggested change**

Keep the pipe in `r.stdin`. Use a separate input for `r.in` only if the output terminal matches the controlling terminal and masen runs in the foreground. Start raw mode and `copyIn` when `r.in != nil`. Restore the terminal on exit and on failure. Keep the host descriptor outside the sandbox. Without a usable terminal, make `/dev/tty` fail promptly.

Extend [TestProcTerminalLayout](../e2e/process_test.go#L247) with this setup. Send the dummy answer only after the prompt appears. Check that the program receives both lines separately and that the terminal shows no answer. Check the terminal settings after exit.

## 6. Resolve directory links before processing parent directories

**Action taken:** done as suggested. The tests cover the relative form, the absolute form and a working directory reached through a link.

**High priority.** `--import` can copy the wrong project even with ordinary LF line endings.

1. Create sibling directories `left`, `right` and `dest`. Create `right/sub`.
2. Run `ln -s ../right/sub left/link` from their parent directory.
3. Give `left` a writable project with an entrypoint named `left`. Give `right` a read-only project with an entrypoint named `right`.
4. From `dest`, run `masen --import ../left/link/..`. Accept the text unchanged.
5. Run `masen --inspect`.

The operating system resolves the source to `right`. The import exited 0 and the preview showed `left` and `rw`. Using the full absolute path gave the same result. Use `masen --import ../right` to avoid this case.

[dirSource](../internal/hostrun/import.go#L76) checks the original path. [dirProject](../internal/hostrun/import.go#L89) calls `filepath.Abs`, which removes `link/..` before it resolves the link.

Pass `cfg.Cwd` to `dirProject` as `cwd`. Use the physical working directory to build the path. Avoid `filepath.Join` here because it also cleans the path.

```go
if !filepath.IsAbs(dir) {
	dir = cwd + "/" + dir
}
abs, err := filepath.EvalSymlinks(dir)
```

I checked this example against `os.Stat` with relative and absolute paths and a working directory reached through a link. Extend [TestImportFromDir](../e2e/import_test.go#L223) with both path forms. Check for `right` and `ro` in the destination.

## 7. Leave input after Enter for the selected program

**Action taken:** done as suggested. The tests cover lines of 11 and 101 bytes on a pipe, and a line on a pseudo-terminal.

**Medium priority.** I selected a program that reads one line. I sent `"\rfirst line\r"` to the menu in one terminal write. The program waited until I sent another line. It received only the second line in all three runs.

[The menu](../internal/menu/menu.go#L141) reads up to 64 bytes. It returns at Enter and loses the rest of that read. A longer line can lose only its first part.

Change the buffer to `buf := make([]byte, 1)`. Keep `pending` for escape sequences. Add a test beside [TestTerminalIsGivenBack](../internal/menu/menu_test.go#L350). Write `down + enter + line` to a pipe once, then close the writer. Check that `run` selects index 1. Read the same pipe and compare the remaining bytes with `line`.

The current menu left 0 of 11 bytes and 41 of 101 bytes. With the one-byte buffer, both cases and all existing menu tests passed in a temporary Go overlay.

## 8. Distinguish a missing interpreter from a missing command

**Action taken:** done as suggested. Only a failed lookup can give 127. The error text is the same as before.

**Medium priority for scripts.** I ran `masen ./script` with an executable file that started with `#!/not-installed/my-python`. It returned 127, the same as `masen ./absent`. The [manual](../manual/exit-codes.md#codes) specifies 126 when masen finds a program but cannot run it.

[runProgram](../internal/sandboxinit/sandboxinit.go#L157) found the script. `cmd.Start()` returned `ENOENT` because the interpreter was missing. [startFailure](../internal/sandboxinit/sandboxinit.go#L213) treats that error as a failed lookup.

Return 127 for a missing program during lookup. Return 126 if `cmd.Start()` fails after a successful lookup. Keep the original error text. Add the executable script to [TestExitCodes](../internal/sandboxinit/integration_test.go#L154) with mode `0755` and expected code 126. Keep the missing path case at 127.

## Verification

**Action taken:** formatting, vet, unit tests, integration tests, end-to-end tests and the Linux builds for amd64 and arm64 passed on `main` after the merge. The coverage run of `internal/project` passed on the feature branch. The race detector and `govulncheck` were not run.

Formatting, vet, unit and integration tests passed. Static Linux builds passed for amd64 and arm64. All 74 top-level end-to-end tests passed on Linux arm64. Two ownership subtests skipped because this account cannot change file ownership.

The separate coverage run fails on the unchanged checkout as described in section 3. I did not run the race detector, `govulncheck`, GUI applications or live logins. No implementation or test changes were applied to the checkout.
