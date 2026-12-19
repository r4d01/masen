# Profile save

## Why
`profile.Save` does folder creation, rechecks, conflict detection, the temporary write, publication and the directory sync in one function, and repeats `checkFolders` just before `readChecked` runs it again. A directory open or sync error after the rename or link reports a plain failure although the new profile is already in place, and the comment promises more conflict protection than the code gives. This feature separates writing from publishing, tells the user when the new file is in place despite an error, makes the conflict window honest, and removes the unused `Original.mode`.

## Design
- **Steps of `profile.Save`:** recheck, create folders, compare with the original (conflict), write and sync the temporary file, publish (rename, or link and remove the temporary name), sync the folder. The steps from the temporary write on become small helpers. The extra `checkFolders` call goes: the following `readChecked` starts with it, so the checks still run before and after folder creation.
- **Error after publishing:** a folder open or sync error after publishing returns its own error type. hostrun prints `masen: <folder>: <error>; <profile> saved, but may not survive a crash`, exits 125 and doesn't keep the editing copy. If the text also fails a check, it then prints the usual `masen: <profile>: <first error>; saved`. README quote and tests change together.
- **Conflict window:** documented only. The `Save` comment states that a change between the final comparison and the rename, including the temporary write and sync, is overwritten without a conflict. The step order stays.
- **`Original.mode` removed:** `checked.mode` and `TestSaveExistingKeepsMode` stay; `TestReadForEditResults` stops reading it.
- **`load.go`:** the stale "feature 033" sentence in the `readChecked` comment goes.
- **Unchanged:** conflict copy, permissions, no-follow, exclusive creation.
- **Tests:** a failure before publishing (nothing left behind, profile unchanged) and after publishing (new profile in place, new message), using an injectable folder sync like `afterChecks`.

## Out of scope
- Closing or narrowing the conflict window (no exchange, locking or reordering).
- The editing session itself: editor, unchanged-import question, signals, the 1 MiB rule.
- `readChecked`'s checks and their order; only its comment changes.
- Moving error quotes to `manual/` (user-docs); the README is updated in place.
- Other review items: dead code and `flags.go` (simplify), test isolation (test-hygiene).

## Tasks

### 01-save-steps
- **Status:** to do
- **Goal:** Split `profile.Save` into the Design's steps, drop the extra `checkFolders`, document the conflict window, remove `Original.mode` and the "feature 033" sentence. A folder open or sync error after publishing returns a new `*profile.SyncError` (folder and cause).
- **Touches:** internal/profile/edit.go, internal/profile/edit_test.go, internal/profile/load.go
- **Depends on:** none
- **Architecture:** Components (`internal/profile`), Decisions (editor on a private 0600 copy), Test commands
- **Done when:** a failure before publishing leaves profile and folders unchanged and no temporary file; a folder sync failure (injectable, like `afterChecks`) leaves the new profile in place and returns `*SyncError`; `TestSaveExistingKeepsMode` passes; lint, unit and integration tests pass.

### 02-saved-message
- **Status:** to do
- **Goal:** The editing session reports a `*profile.SyncError` as `masen: <folder>: <error>; <profile> saved, but may not survive a crash`, exit 125, editing copy not kept; if the text also fails a check, the usual `; saved` line follows. The save function becomes an `editEnv` field (default `profile.Save`) so tests can inject the error.
- **Touches:** internal/hostrun/session.go, internal/hostrun edit tests, README.md
- **Depends on:** 01-save-steps
- **Architecture:** Components (`internal/hostrun`), Test commands
- **Done when:** tests check the exact lines and exit 125 for a valid text and for one that fails a check; the README quotes the new message and a test checks it; lint, unit, integration and end-to-end tests pass.
