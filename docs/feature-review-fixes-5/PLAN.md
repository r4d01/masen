# Review fixes 5

## Why
A fifth review found four small problems. An import error can print a password or a token from a URL. masen ignores null items in grant lists. Some mount errors do not name their profile, and one terminal test waits without need. After this feature, these errors are safe and clear, and the test is simple.

## Design
- **Display of a URL:** errors omit the user information, the query and the fragment. `source.Display` does this for a source with `://`, and it returns a local path unchanged. If the URL is malformed, it returns `<invalid URL>`.
- **Refused redirect:** the redirect error uses the parsed URL and not `Display`. A target such as `http:foo?token=X` has no `://`, so `Display` would print it unchanged. Both use one small helper for a `*url.URL`.
- **Malformed redirect:** `net/http` puts the raw `Location` value in its error. `fetch` finds this error by the start of its text. It returns `the server sent a redirect with an invalid URL`.
- **Request and escape:** the request keeps the original URL. The `summary.Escape` calls stay.
- **Null items:** masen refuses a null item in `env`, `allow` and `ports`, at the top level and in profiles. One type, `grantList`, does this for the three fields. The message is `line N: null item in a grant list. Remove the item or quote the name`. An empty list, a null field and an empty mount mode stay valid.
- **Profile in mount errors:** the caller of `resolveSpelling` adds `profile NAME:` to each of its errors. `missingError` no longer adds it. Top-level and `--mount` messages do not change.

## Out of scope
- The import header rule in the architecture. The architect changes it separately.
- The profile name in errors about planted links and file types (`checkLinks`, `checkType`).
- `use` and `command` lists. They already refuse null items.
- A mistyped URL without `://`, for example `https:/h/x?token=X`. It is a local path, and masen prints it unchanged.

## Tasks

### 01-url-display
- **Status:** to do
- **Goal:** Keep credentials, queries and fragments of URLs out of import errors.
- **Touches:** internal/source/, internal/hostrun/ (import.go, import_integration_test.go), manual/import-edit.md
- **Depends on:** none
- **Architecture:** Components (`source`, `hostrun`), Rules, Test commands
- **Done when:**
  - Both errors of `Check` and the `cannot read` error use `Display`. Tests cover user information, a query, a fragment, a malformed URL and a local name with `?`.
  - Tests cover a refused redirect to `http://` with user information and a query, and to `http:foo?token=X`. A malformed `Location` gives the new message. No error contains the dummy values.
  - The URL import test gives the reader the complete URL once. For a 404, stderr keeps the host, the path and the cause without the dummy values. `?raw=1` still reaches the server.
  - The manual tells what masen omits from the source URL in an error. It quotes the malformed redirect message, and a test checks the quote.

### 02-null-items
- **Status:** to do
- **Goal:** Refuse null items in `env`, `allow` and `ports`, and name the line.
- **Touches:** internal/project/ (project.go, project_test.go), internal/hostrun/ (hostrun_test.go, edit_integration_test.go), manual/profiles.md
- **Depends on:** none
- **Architecture:** Components (`project`), Decisions (one preparation step), Test commands
- **Done when:**
  - Tests cover the three fields at both levels, with `NULL`, `~`, a bare `-` and an alias to a null.
  - Integer ports, empty lists, a null field, `"NULL"` and empty mount modes stay valid. The error for a value that is not a list does not change.
  - Save and the next preview exit 125 with the same error. Only the save error ends in `; saved`.
  - "Format" in the manual gives the rule and quotes the message, and a test checks the quote.

### 03-profile-in-path-errors
- **Status:** to do
- **Goal:** Name the profile in each error of `resolveSpelling`.
- **Touches:** internal/spec/ (build.go, build_test.go), manual/mounts.md
- **Depends on:** none
- **Architecture:** Components (`spec`), Rules, Test commands
- **Done when:**
  - Tests check the exact profile message for a file at `~/cache/` and for a path that changes target after cleaning.
  - The missing path messages are the same as before, with the prefix once. The top-level and `--mount` messages do not change.
  - The manual quotes `masen: profile tools: mount "~/cache/": /home/you/cache is not a directory`, and a test checks the quote.

### 04-terminal-test
- **Status:** to do
- **Goal:** Make the queued input test read an exact text without extra waits.
- **Touches:** internal/term/term_integration_test.go
- **Depends on:** none
- **Architecture:** Components (`term`), Test commands
- **Done when:**
  - The test writes `LINE42\nEND` and expects `LINE42\r\nEND`. `readExactly` sets one deadline of three seconds, checks its error and uses `io.ReadFull`.
  - The test passes with `-count=20`. It fails when the developer temporarily disables the newline fix.
