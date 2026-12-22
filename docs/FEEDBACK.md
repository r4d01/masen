# masen feedback

Reviewed `main` at `572ee89` on 2026-12-22. The [previous review and responses](https://github.com/r4d01/masen/blob/572ee89680cf9a73975fd308d534a95a4fe0444e/docs/FEEDBACK.md) remain in Git.

**All six previous items are closed.** Fix the URL output first. Then decide whether to reject null list items. That change would affect previously accepted project files. The other changes are small and independent.

## Actions taken

This section and each paragraph that starts with **Action taken** are answers to the review. The other text is the original review, and its links and line numbers refer to `572ee89`. The changes are in the feature `review-fixes-5` (merge `eadbfda`). Section 3 also names one later change.

| Section | Result |
| --- | --- |
| 1. URL values in import errors | Done, and extended to malformed redirects |
| 2. Null items | Done. masen refuses them |
| 3. Profile name in mount errors | Done |
| 4. Terminal test | Done |
| 5. Import header rule | Done |

## What I verified

| Previous item | Result |
| --- | --- |
| Menu size | Down and Enter ran the second entry with 0 × 0, 0 × 80 and 24 × 0 terminals. The terminal settings were restored. A 2 × 80 terminal still gave exit 125. |
| Redirected stdin | `masen echo LINE42 </dev/null` produced `LINE42\r\n`. The extra 100 ms wait was gone. Queued input survived. |
| Directory search | With `sub` at mode `0600`, `../sub/../notes` failed and `../notes` worked. Both worked at `0700`. |
| Background job | The test passed with a group-writable `.config` in the caller's home. The helper uses its own home and the binary from its parent. |
| Missing mounts | The starter previews named `claude` and `vscode`. Only the directory error suggested creating a directory. |
| Cleanup | `TestResolveMountsPaths` now tests the production path. The unused `expand` helper and the two stale comments are gone. |

The [README quick start](../README.md#a-project-file-and-an-entrypoint) printed `hello`. I also used a project path with spaces, a hidden file, a symlink and two profiles. Each preview matched its launch. Only the `rw` profile changed the host file. I found no reason to restructure the CLI or rewrite the quick start.

## 1. Keep URL credentials and query values out of import errors

**Action taken:** done, with two differences. The error of a refused redirect formats the parsed URL, because a target such as `http:foo?token=X` has no `://`. An opaque URL shows as `<invalid URL>`.

The review did not include a malformed redirect. Its error from `net/http` contained the raw `Location` value. masen now prints `the server sent a redirect with an invalid URL`. It finds this error by the start of its text, and a test fails if Go changes that text.

**Medium priority.** This command needs no network. The wrong suffix stops the import before a download.

```sh
masen --import 'https://example.invalid/x.yaml?token=DEMO#EXTRA'
```

The error included `?token=DEMO#EXTRA`. A simulated HTTP 404 for a valid template URL also printed `demo:PASS@` and the entire query. Users can copy these values into logs or bug reports.

Use one display function in [source.Check](../internal/source/source.go#L33), [the redirect refusal](../internal/source/source.go#L98) and [the read error](../internal/hostrun/import.go#L61). Keep the original URL for the request. Keep `summary.Escape` for terminal output.

```go
func Display(src string) string {
	if !strings.Contains(src, "://") {
		return src
	}
	u, err := url.Parse(src)
	if err != nil || u.Opaque != "" {
		return "<invalid URL>"
	}
	u.User, u.RawQuery, u.ForceQuery = nil, "", false
	u.Fragment, u.RawFragment = "", ""
	return u.String()
}
```

- Change [the query test](../internal/source/source_test.go#L30) to expect `https://h/x`. Cover a malformed URL and a local filename with `?`.
- Extend [the URL import test](../internal/hostrun/import_integration_test.go#L273). Check that the reader gets the complete URL once. Return a 404 and check that stderr keeps the host, path and cause without the dummy values.
- Add a query to [the refused redirect](../internal/source/source_integration_test.go#L38). Keep the existing success case that sends `?raw=1`.
- Add this sentence to [Importing a template](../manual/import-edit.md#importing-a-template). “When masen prints the source URL in an error, it omits the user information, query and fragment.”

## 2. Report null items in `env`, `allow` and `ports`

**Action taken:** done as recommended. The changelog lists it as a breaking change. The code calls `ShortTag` on the item without `followAlias`, because the YAML library follows the alias itself. A test covers an alias to a null value. `use` and `command` lists already refused null items.

**Usability and compatibility.** I set both `NULL` and `READY` in the host environment. Import and preview returned 0 for each example.

| YAML | What the preview showed |
| --- | --- |
| `env: [NULL, READY]` | Only `READY` from this list |
| `env: ["NULL", READY]` | Both names |
| `allow: [null, example.com]` | Only `example.com` |
| `ports: [3000, null]` | Only port 3000 |

The YAML decoder skips null items when it fills the three `[]string` fields in [Grants](../internal/project/project.go#L23). A bare `-` in a block list also disappears. This affects the top level and profiles.

I recommend reporting the line so the user can correct the list. Use a single `type grantList []string` for those three fields. In `UnmarshalYAML`, decode into a local `[]string` with `n.Decode(&values)`. Return any decode error. Check the original nodes before assigning `*g = values`.

```go
for _, item := range n.Content {
	if followAlias(item).ShortTag() == "!!null" {
		return fmt.Errorf("line %d: null item in a grant list. Remove the item or quote the name", item.Line)
	}
}
```

Use the existing [followAlias](../internal/project/variables.go#L143). Test both levels beside [TestPortsDecode](../internal/project/project_test.go#L528). Keep integer ports, empty lists, quoted names and empty mount modes valid. Check exit 125 after save and on the next preview. Only the save error ends in `; saved`.

Add the rule to [Format](../manual/profiles.md#format) and [Unreleased](../CHANGELOG.md#unreleased). “Remove empty list items from `env`, `allow` and `ports`. Quote a literal name such as `"NULL"`.”

## 3. Keep the profile name when a mount has the wrong type

**Action taken:** done as suggested. A later change on the branch `feature/profile-in-mount-errors` also names the profile in the errors about planted links and unsupported file types.

**Low priority.** The previous fix covers missing paths. With `mounts: {"~/cache/": ro}` in profile `tools`, I created a regular file at `~/cache`. The error lost the profile name. Removing the file brought the name back.

Move the prefix from [missingError](../internal/spec/build.go#L287) to [the caller of resolveSpelling](../internal/spec/build.go#L77). Keep the existing hints. [Origin.String](../internal/spec/types.go#L70) already supplies `profile NAME`.

```go
if err != nil {
	if sp.Origin.kind == kindProfile {
		return Spec{}, fmt.Errorf("%s: %w", sp.Origin, err)
	}
	return Spec{}, err
}
```

Extend [TestMissingPathInProfile](../internal/spec/build_test.go#L258) with `f.files("/home/u/cache")` and `build("~/cache/")`. Check the exact message and preserve the command-line case. Add this example to [the manual](../manual/mounts.md#L110).

```text
masen: profile tools: mount "~/cache/": /home/you/cache is not a directory
```

## 4. Simplify the terminal test

**Action taken:** done as suggested. The package passed 20 runs. With the newline fix disabled, the test failed with `"LINE42\r\r\nEN"`.

[readExactly](../internal/term/term_integration_test.go#L387) ignores read errors and waits 100 ms for extra output on every success. The regression inserts a carriage return before the newline.

In [the queued input test](../internal/term/term_integration_test.go#L333), write `"LINE42\nEND"` and expect `"LINE42\r\nEND"`. Set one three-second read deadline and check its error. Replace the polling loop and final read with the following code. Keep the string comparison.

```go
got := make([]byte, len(want))
if _, err := io.ReadFull(f, got); err != nil {
	t.Fatal(err)
}
```

This checks the bytes through `END`. It passed 20 runs. When I disabled the newline fix in a temporary build, it failed with `"LINE42\r\r\nEN"`.

## 5. Clarify the import header rule for agents

**Action taken:** done with almost the same wording. The text says "the working directory" and not "directory paths".

[Architecture](ARCHITECTURE.md#L86) says directory paths need no character rule. That applies to variable expansion. [ImportText](../internal/project/import.go#L26) writes the directory into a comment before YAML decoding. Replace the broad statement with this wording.

> masen expands variables after it decodes YAML. During import, masen also writes the working directory into the first comment. This path must be UTF-8 and cannot contain control characters, U+2028 or U+2029.

## Verification

**Action taken:** formatting, vet, unit tests, integration tests, end-to-end tests and the Linux builds for amd64 and arm64 passed on `main` after the merge. `govulncheck` passed on the feature branch before the merge. It has one finding in a required module, but masen does not appear to call that code. The coverage run and the race detector were not run.

I used Linux arm64, Go 1.27.5 and bubblewrap 0.12.0. Formatting, all three vet checks, unit tests, coverage, integration tests and static Linux builds for amd64 and arm64 passed.

I tested sections 1–4 together in a temporary Go overlay. The integration suite passed. Both builds passed 92 top-level end-to-end tests. Two ownership subtests skipped because this account cannot change ownership. The background helper skipped its standalone invocation and ran through the parent test.

I did not run the race detector, `govulncheck`, GUI applications or live logins. Only this review changed in the checkout.
