# masen feedback

Reviewed `main` at `607efbd` on 2026-12-21. The comparison starts at `0769c95`, which contains the previous feedback.

**Fix draft recovery first. Then make the scope of `--inspect` clear.** Both changes can preserve the current command line and project file format.

## Actions taken

This section and each paragraph that starts with **Action taken** are answers to the review. The other text is the original review, and its links and line numbers refer to `607efbd`.

| Section | Result | Feature |
| --- | --- | --- |
| 1. Unreadable draft | Done | `review-fixes` (merge `4550001`) |
| 2. Scope of `--inspect` | Done, with a different position of the next command | `review-fixes` |
| 3. Unused profiles | Done. masen checks every profile on save and load | `profile-checks` (merge `c163ef0`) |
| 4. Simplifications | Done, but the reuse of the prepared top level is rejected | `profile-checks` |
| 5. Manual and starter example | Done, also the optional `gh-status` | `review-fixes` |

## What improved

- A failed write now leaves a complete draft. I forced a 256-byte write limit and recovered all 728 bytes. No partial project file appeared.
- The signal tests passed. I also checked interrupts with inherited signal settings and tested the menu in a narrow terminal.
- A named inspection and a named run show the same grants. The summary shows each grant’s source and the working directory mode.
- Profiles separate access by tool. A direct command gets the top level. Directory imports keep variables that masen expands when it reads the new file.
- The README now works as a quick start. Keep one small example there. Put detailed rules in the manual.

## 1. High priority — keep an unreadable draft after a successful edit

**Action taken:** done. masen keeps a regular draft that it cannot open or read. It exits 125 and prints the cause and the path of the draft. This applies to `--edit` and `--import`. masen still refuses a symlink or another nonregular file and removes the editing directory. The tests check the full message and the full text of the draft.

[Editing session](../internal/hostrun/session.go#L119) · [Reading the copy](../internal/hostrun/session.go#L305) · [Existing tests](../internal/hostrun/edit_integration_test.go#L379)

I reproduced this with `--edit` as an ordinary user. The project file contained `allow: [old.example]`. This test editor wrote new text and exited successfully.

```sh
#!/bin/sh
printf 'allow: [new.example]\n' > "$1"
chmod 000 "$1"
```

masen exited 125 and reported `not a regular file` and `permission denied`. The original file survived. The only copy of the new text disappeared.

`readCopy` calls every open failure a file type error. The caller returns with `keep` still false, so the deferred cleanup deletes the directory. `--import` uses this code too.

**Suggested fix**

Return the underlying open, stat or read error. On failure, check the path with `os.Lstat`. Keep a regular draft and print its escaped path. For example, put this branch inside the existing error handler.

```go
if info, statErr := os.Lstat(copyPath); statErr == nil && info.Mode().IsRegular() {
	keep = true
	return failf(s.env.stderr, "cannot read editing copy: %s; not saved, your text is in %s",
		summary.Escape(err.Error()), summary.Escape(copyPath))
}
```

Keep the separate refusal for a symlink or other nonregular file. Keep `O_NOFOLLOW`, `O_NONBLOCK` and the size limit. Do not follow a link to recover a draft.

Test both commands with an unreadable regular file. Assert exit 125, the recovery path and the original project state. Restore read permission in the test and compare the full text. Keep `TestEditCopyReplacedByNonFile` passing. Add this case to the [editing outcomes](../manual/import-edit.md#exit-codes).

## 2. High priority for usability — say which command the preview covers

**Action taken:** done, with two differences from the suggestion.

- The label `Preview for masen PROGRAM (top level only).` is before the summary. The next command is after the entrypoint list, because a long summary can hide a line at the start.
- The line `To see all names, run masen --inspect` shows only when an error omits names. This also applies to the error for a small terminal, which always showed the line before.

The help, the README and the manual describe the scope of `--inspect`.

[Selection](../internal/hostrun/hostrun.go#L165) · [Summary](../internal/summary/summary.go#L198) · [Help](../internal/hostrun/flags.go#L39) · [Manual](../manual/usage.md#inspect)

The manual describes the current behavior correctly. The short help says that `--inspect` shows what a run gets. With one entrypoint, a user can easily preview different access from the next run.

```yaml
profiles:
  - name: demo
    mounts: {".": ro}
    env: [DEMO_MARKER]
    allow: [example.invalid]
entrypoints:
  - name: show
    use: [demo]
    command: [printenv, DEMO_MARKER]
```

I imported this file into a temporary project and set `DEMO_MARKER=test_value` in the host environment.

| Command | Working directory | Marker and allowed host |
| --- | --- | --- |
| `masen --inspect` or `masen printenv DEMO_MARKER` | `rw` | Absent |
| `masen --inspect --entrypoint show` | `ro` | Listed by name |
| `masen` or `masen --entrypoint show` | `ro` | Printed `test_value`. The summary listed the host |

Keep the top-level preview. Label it before the grants when the file has entrypoints. With one entrypoint, show the exact next command.

```text
Preview for masen PROGRAM (top level only).
To preview plain masen, run masen --inspect --entrypoint show
```

With several choices, use `masen --inspect --entrypoint NAME`. Keep command arguments and environment values out of the preview. In the [README](../README.md#L97), put `masen --inspect --entrypoint hello` before `masen`. Explain that `masen --inspect` lists all choices.

Test zero, one and several entrypoints. Compare the named preview with the run as in [the existing test](../e2e/profiles_test.go#L70). Test the one-entrypoint case with different grants. Confirm that inspection opens no ports and starts no program. Update the quoted output in the manual and CLI tests together.

With 24 entries, a wrong name and a nonterminal selection both end with `and 14 more`. The small-terminal error already tells users how to see all names. Add `To see all names, run masen --inspect` once to each [truncated list](../internal/hostrun/hostrun.go#L232).

## 3. Decide when to report errors in unused profiles

**Action taken:** done. masen checks the top level, each profile alone and each entrypoint, in this order. An invalid value in an unused profile now stops every run, also `masen PROGRAM`. The error starts with the name of the profile, for example `profile spare: env name "HOME" is set by masen itself`. The check for an `rw` mount of the config directory also applies to each profile. Two profiles that conflict are an error only of an entrypoint that uses both. The changelog marks this change as breaking.

[Project checks](../internal/project/project.go#L71) · [Preparation](../internal/hostrun/checks.go#L97) · [Value rules](../internal/spec/prepare.go#L44)

I imported `profiles: [{name: spare, env: [HOME]}]`. Import and inspection both exited 0. After I added `use: [spare]` to an entrypoint, the save returned 125 with `; saved`. The next inspection also failed. The error named the entrypoint and `HOME`, but omitted `spare`.

I saw the same delay for `ports: ["::3000"]`, `allow: ["bad host"]` and `mounts: {"/proc": ro}`. An invalid mount mode or an unknown variable fails immediately, even in an unused profile.

I recommend checking individual values in every profile on save and load. This changes which existing files pass validation. Keep the rules in `spec`. Include the source in the error, for example `profile spare: env name "HOME" is set by masen itself`.

Check conflicts only when grants apply to the same run. Two separate profiles may legitimately give the same directory different modes. Continue to check file existence and device types only for the selected run or preview.

Test unused and selected profiles with the same invalid value. Test two valid profiles separately, then combine them to force a conflict. Keep the same diagnostic across save, inspection and launch, except for the save status.

## 4. Simplify the code in small steps

Production Go files under `cmd` and `internal` grew from 6,538 to 7,208 lines, including comments. Go tests in those directories grew from 10,192 to 11,638 lines. The module still has three direct dependencies. I found one unreachable error branch and no clear case for deleting an entire production function.

### Remove the impossible error

**Action taken:** done.

[buildEnv](../internal/spec/env.go#L76) always returns a nil error. [Build](../internal/spec/build.go#L134) checks that error. Change the signature and the call.

```go
// In env.go
func buildEnv(env []string, keys []EnvName, home string) (vars []EnvVar, unset []EnvName) {
	// Keep the existing logic.
	return vars, unset
}

// In Build
vars, unset := buildEnv(in.Env, in.Prepared.EnvKeys, home)
```

Remove the error check in `Build`. Update `env_test.go`. Keep tests for reserved names, unset names, duplicate assignments and the first grant source.

### Share the YAML tree for line numbers

**Action taken:** done. The new tests for messages, line numbers and error order passed before and after the change.

[Parse](../internal/project/load.go#L166) decodes a valid project file strictly. [checkUse](../internal/project/profiles.go#L89) and [expandProject](../internal/project/variables.go#L95) each parse the same bytes again for line numbers.

Keep the strict decoder with `KnownFields(true)`. Create one `yaml.Node` in `Parse` after strict decoding. Handle the parse error there. For a nonempty document, call `p.checkUse(root)` and `expandProject(&p, root, vars)` with `root := doc.Content[0]`.

Keep the error order and line numbers. Test empty files, comments, unknown fields, aliases, missing nodes, bad profile references and variable errors.

### Reuse the prepared top level

**Action taken:** the reuse is rejected. It adds a special case and a shared value, and saves only a few checks. The test with two runs is not necessary without the reuse.

The other two items are done. Entrypoints find their profiles by name in a map. An end-to-end test imports the starter and checks that each entrypoint shows its own login or socket, and not those of the other two. The starter unit tests still select the profiles with their own code.

[prepareProject](../internal/hostrun/checks.go#L97) prepares the entire top level again for each entrypoint without profiles. This repeats path and configuration directory checks.

```go
// At the start of the entrypoint loop
if len(ep.Use) == 0 {
	pf.entrypoints[ep.Name] = pf.top
	continue
}
```

Keep the shared result read-only. Build two runs from it with different command-line mounts and ports. Check that the first run changes neither the second run nor the top level.

For entries with profiles, build a lookup by name once. Still iterate over `ep.Use` in order. The [starter tests](../internal/project/starter_template_test.go#L48) also implement profile selection. Add a test of the starter through the real CLI so those tests cannot hide a selection error.

### Remove small duplications and misleading names

**Action taken:** done, with one difference. The new import test checks exit 125, `; saved`, both source names and the file contents, but it does not start masen again. The end-to-end test `TestRunRefusesEntrypointConflict` checks both source names at a run.

- [Host variables](../internal/hostrun/hostrun.go#L98) repeat [Host.variables](../internal/project/load.go#L158). Export `Host.Variables` and use `hostFor(s.env.getenv).Variables(s.cfg.Cwd)` after a save.
- [Import](../internal/hostrun/import.go#L71) checks the source suffix and URL twice. Classify local paths with one `os.Stat`. Preserve the current errors for missing directories and invalid templates.
- [Package comment](../internal/project/project.go#L1) can start with `// Package project locates, checks and decodes masen project files.`
- [TestRunStubsReturn125](../cmd/masen/main_test.go#L38) calls the real roles. Rename it to `TestRunWithoutRequiredArgumentsReturns125`.
- [TestSaveRefusesConflictInEntrypoint](../e2e/profiles_test.go#L85) writes a fixture directly and runs `true`. Rename it to `TestRunRefusesEntrypointConflict`. Add an import test with `.: ro` at the top level and `.: rw` in profile `wide`. Assign `use: [wide]` to an entrypoint. Check exit 125, `; saved` and the file contents. Verify that the next run names both sources.

## 5. Correct the manual and starter example

**Action taken:** done, also the optional last item. The starter entrypoint is now `gh-status`. The comment in the README clone command stays, because a program that can write the source can change your next build.

These corrections were not in the review:

- `manual/import-edit.md` had the same error about mounts with the same path.
- Four texts about browser profiles said "project file" in place of "profile".
- The example of an entrypoint error in `manual/profiles.md` did not show the path of the project file.

| Location | Suggested replacement |
| --- | --- |
| [Project files](../manual/profiles.md#L48) | “A repeated YAML key is an error. Mounts with the same destination and mode merge, including command-line mounts. Different modes conflict.” Move `use` beside `command` and `description`. |
| [Starter recipe](../manual/recipes.md#L168) | “`masen true` checks the top level. Use `masen --inspect --entrypoint claude` to check the Claude mounts.” I verified that `masen true` succeeded in a clean home and the named preview reported a missing path. |
| [VS Code recipe](../manual/recipes.md#L136) | Restore the literal Debian path `/etc/profile`. The text currently says `/etc/project file`. |
| [Exit 125](../manual/exit-codes.md#L11) | Remove “except a save or no changes”. Keep the existing link to the editing outcomes below the table. |
| [Install](../README.md#L44) | “Keep the masen and bwrap executables outside the working directory and all writable mounts.” The [installation guide](../manual/install.md#L30) allows the source checkout inside the sandbox. |
| [GitHub CLI starter](../templates/starter.yaml.tmpl#L83) | Consider `name: gh-status` with `command: [gh, auth, status]` and `use: [git, gh]`. Explain that each entrypoint runs a fixed command. |

The last item is optional. `masen --entrypoint gh auth status` rejects the extra arguments. `masen gh auth status` gets no profile grants. A useful fixed example avoids both surprises. Update the recipe, template and tests together if the name changes.

## Verification

**Action taken:** formatting, Go vet, the unit tests, the integration tests and the end-to-end tests passed on `main` after both merges. The Linux builds for amd64 and arm64 and `govulncheck` passed on the last commit of each feature. Nobody tested `gh auth status` with a real login.

- Formatting, Go vet for all three tag sets, unit tests and integration tests passed. Static Linux builds passed for amd64 and arm64.
- All 74 top-level end-to-end tests passed on Linux arm64 with bubblewrap 0.12.0. Two ownership subtests skipped because the account could not change file ownership.
- I tested the CLI with temporary home directories, local templates and a pseudo-terminal. I did not run the race detector, GUI applications or live third-party logins.
- The usability findings come from command-line trials. No user study took place. I ran the example editor and the profile example. The Go changes are proposals.
