# masen feedback

Reviewed `main` at `503f184` on 2026-12-22. The [previous review and implementation notes](https://github.com/r4d01/masen/blob/503f184db64550e1e3c7b2dd3b472147518a0d75/docs/FEEDBACK.md) remain in Git.

**The previous priorities are resolved.** I found no blocker in the workflows I tested. Start with the preview hint and the documentation tests. The first can change the access a user previews. The second can let invalid examples pass.

## Actions taken

This section and each paragraph that starts with **Action taken** are answers to the review. The other text is the original review, and its links and line numbers refer to `503f184`. All changes are in the feature `review-follow-up` (merge `74a11fb`).

| Section | Result |
| --- | --- |
| 1. Preview hint | Done, with a small change of the text |
| 2. Documentation examples | Done |
| 3. Directory import | Done |
| 4. YAML error lines | Done |
| 5. Starter and manual | The manual is corrected. The GitHub CLI is removed from the starter |

## What I verified

- Both `--edit` and `--import` preserved the complete draft after the editor made it unreadable. I restored read permission and compared the text.
- The preview now identifies the top level and lists the entrypoints. Named previews matched actual runs. A write failed with the read-only profile and succeeded with the writable profile.
- I repeated all five unused-profile cases from the previous review. The save and the next inspection reported the same cause and profile name. Only the save added `; saved`.
- The parser shares the YAML tree for line numbers. The impossible `buildEnv` error is gone. I found no clearly unused production function. Keep the decision to avoid sharing prepared values between entrypoints.

## 1. Keep temporary grants in the next preview

**Action taken:** done, with two differences from the suggestion.

- The hint says "an entrypoint", not "this entrypoint". One sentence is then correct for one name and for `NAME`.
- The truncated list always says `To see all names, run masen --inspect or masen --edit`. masen does not check if the inspection can succeed.

The tests cover a mount, a mount path with spaces and a port, each with one and with two entrypoints.

**Medium priority.** The suggested command drops `--mount` and `--port`. I imported `templates/minimal.yaml.tmpl` and followed the suggestion verbatim.

| Command | Working directory | Planned host port |
| --- | --- | --- |
| `masen --inspect --mount .:ro --port 8123:3000` | `ro` | 8123 |
| Suggested `masen --inspect --entrypoint hello` | `rw` | None |
| `masen --inspect --mount .:ro --port 8123:3000 --entrypoint hello` | `ro` | 8123 |

The preview itself is accurate for each command. The new hint changes which command the user checks.

In [hostrun](../internal/hostrun/hostrun.go#L189), check `len(opts.mounts) + len(opts.ports) > 0`. In that case, change the [hint](../internal/summary/summary.go#L223) to the following text.

```text
To preview this entrypoint with the same options, add --entrypoint hello to your command.
```

Use `NAME` for several choices. Keep the existing command when there are no temporary grants. This avoids quoting user paths for a shell.

Extend [TestInspectNoMarkerAndRefusals](../e2e/inspect_test.go#L42), which currently expects the shorter command even with a mount. Test a port and a path containing spaces. Update [the manual](../manual/usage.md#inspect) with the new hint.

**Related case.** With 13 entrypoints and a missing top-level mount, an unknown name led me to `masen --inspect`. It failed before listing the names. The [truncated list](../internal/hostrun/hostrun.go#L230) could also point to `masen --edit` if inspection fails.

## 2. Check documentation examples with the production code

**Action taken:** done. The tests that read the templates or the YAML examples are now in `internal/hostrun` and use `prepareProject`. With the invalid example in the README, the test failed. The loop `prepareEntrypoint` is gone. `TestImportStarter` does not need overlay support, and it compares complete host names.

**Medium priority.** I appended this example to the README in a temporary checkout. `TestManualYAMLExamplesParse` ran the extra case and passed. Importing the same example returned 125.

```yaml
profiles: [{name: spare, env: [HOME]}]
```

The [manual test](../internal/project/manual_examples_test.go#L40) uses [parseAndCheck](../internal/project/starter_template_test.go#L63). It prepares the top level and entrypoints. It skips profiles that no entrypoint uses. The [production check](../internal/hostrun/checks.go#L100) now checks each profile separately.

Move the example validation into `internal/hostrun` so it can call `prepareProject`. Keep tests for YAML decoding in `internal/project`. For example, after `project.ImportText`, pass the same working directory to both steps.

```go
p, err := project.Parse(text, project.Variables{WorkingDir: cwd, UserID: 1000})
if err != nil {
	t.Fatal(err)
}
if _, err := prepareProject(p, home, cwd); err != nil {
	t.Fatal(err)
}
```

Test the invalid example above and a valid unused profile with a missing read-only path. Only the invalid example should fail. Remove the test-only `prepareEntrypoint` loop once the production checks cover the templates.

**Two small improvements to [TestImportStarter](../e2e/import_test.go#L142)**

- Remove `needOverlay(t)` here. The remaining steps only inspect grants and retry the import. The skip currently omits those checks on older bubblewrap versions.
- Match complete host names in the network section. `strings.Contains("api.github.com", "github.com")` is true. Compare the first field of each network row with the expected host. For example, check that only the Claude preview lists `api.anthropic.com`.

## 3. Report the reason a directory import failed

**Action taken:** done. The error is, for example, `masen: stat /home/you/locked/other: permission denied`. The error for a missing program also said `masen --import TEMPLATE`. It now says `SOURCE` too. The usage line of `--help` still shows the exact forms of the source.

**Medium priority.** I created a directory called `private/old` and removed search permission on `private`. As an ordinary user I ran `masen --import private/old`. The error said that the name needed a `.yaml.tmpl` suffix. Restoring search permission let masen recognize the directory.

[importWith](../internal/hostrun/import.go#L28) handles a missing path and discards other errors from `os.Stat`. The comment says that [source.Check](../internal/source/source.go#L33) reports those errors. That function only checks the name.

Keep the existing missing-path message. Return every other stat error before checking the suffix.

```go
if err != nil {
    return failf(env.stderr, "%s", summary.Escape(err.Error()))
}
```

Test permission denial as an unprivileged user. Expect exit 125, the source path and `permission denied`. Check that the editor never starts and no project file appears.

The [edit error](../internal/hostrun/edit.go#L25), [entrypoint error](../internal/hostrun/hostrun.go#L275) and [summary](../internal/summary/summary.go#L50) still suggest `masen --import <file or URL>`. Use `masen --import SOURCE`. Explain that `SOURCE` can be a template, an HTTPS URL or a project directory. Keep the quoted messages and tests together.

## 4. Make YAML errors point to a real line

**Action taken:** done. One helper adds the line only when masen knows it. The `use` check and both variable checks use the helper. The tests cover direct and merged values, and an alias for a whole mount mapping in a profile.

**Low priority.** A YAML merge at the top level can produce `line 0`. This example reproduced it on import and inspection.

```yaml
<<:
  entrypoints:
    - name: check
      command: [echo]
      use: [missing]
```

The decoder sees the merged entrypoint. [mapValue](../internal/project/variables.go#L158) only looks up direct keys. [checkUse](../internal/project/profiles.go#L89) then gets an empty node.

When the exact line is unavailable, omit the line prefix and retain the entrypoint and missing profile names. Apply the same rule to expansion errors. Test the merged example and keep the exact line for a direct `use` key.

The [mount alias test](../internal/project/variables_test.go#L183) also needs a correction. Both fixtures fail YAML parsing before they test aliases. Replace the first with `mounts: {a: &r ro, b: *r}` and assert `the mode of "b" must be a plain string`. A whole mount mapping can be an alias in another profile. Test that case separately and correct the comment.

## 5. Clarify the starter and manual

**Action taken:** the starter no longer has the `gh` profile and the `gh-status` entrypoint, so the smaller grant is not necessary. The `git` profile keeps `github.com`. The GitHub CLI recipe stays in the manual, still marked as not verified. The manual describes both stages of the checks.

- **GitHub CLI.** The [starter](../templates/starter.yaml.tmpl#L83) gives `gh-status` both `git` and `gh`. Its preview failed without `~/.gitconfig` even with `~/.config/gh/` present. In a temporary template, `use: [gh]` passed and still listed both GitHub hosts. Consider this smaller grant after testing a real login. Update the [recipe](../manual/recipes.md#L164) and credential tests if adopted.
- **Check order.** The [manual](../manual/profiles.md#L108) says masen checks the top level first. With top-level `env: [HOME]` and an invalid profile mount mode, the mode error appears first. Describe both stages in the manual.

> masen first reads the YAML, checks profile references, expands variables and checks mount modes. It then checks grants at the top level, in each profile and in each entrypoint.

## Verification

**Action taken:** formatting, vet, unit tests, integration tests and end-to-end tests passed on `main` after the merge. The Linux builds for amd64 and arm64 passed on the feature branch after the last code change. The race detector and `govulncheck` were not run.

Formatting, vet, unit tests, integration tests and static Linux builds for amd64 and arm64 passed. All 74 top-level end-to-end tests passed on Linux arm64 with bubblewrap 0.12.0. Two ownership subtests skipped because this account cannot change file ownership.

I used temporary homes and projects for the CLI trials. I did not run the race detector, `govulncheck`, GUI applications or a live GitHub login. The proposed changes above remain unimplemented.
