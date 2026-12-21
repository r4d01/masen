# Usability feedback: fixes

## Why
The review of `89f9bac` found that a failed save can discard the user's only complete draft and that the menu can hang after a signal. Errors also differ between save and run. This feature fixes these bugs and the small cleanups next to them. Profile variables, `--inspect` and the usability changes come in later features.

## Design
- Follow sections A, B, C, F1–F4 of `docs/FEEDBACK.md`. Its code is a proposal: check it against the current code.
- A failed save before the new profile is in place keeps the private editing copy and prints its path. The cases that are already handled (conflict, `SyncError`) keep their behavior.
- After a menu signal, masen waits at most one second for its own termination. If the signal is ignored or cannot be sent, it exits 128+N.
- The first profile error names the profile path on save and on run. The text is the same, without the `; saved` ending.
- Error messages stay quoted in `README.md` or the `manual/` page of their topic. Tests check them, so change both in the same task.
- Do not edit the comments of `checkProfile` and `profile.Profile` (F2). Feature `profile-variables` rewrites that code.

## Out of scope
- Section E (one preparation step) and run-time variables, `--import` from a folder, `--inspect`: feature `profile-variables`.
- Sections D and G1–G3: feature `everyday-usability`.
- Closing the conflict window in save (already in `docs/IDEAS.md`).

## Tasks

### 01-save-draft
- **Status:** to do
- **Goal:** A failed save keeps the draft and removes the partial file in the config folder (A1, A2). Simplify the editor flow (F1) and fix the comments of `readCopy`, `readLine` and `profile.Save` (F2).
- **Touches:** internal/profile/edit.go, internal/hostrun/session.go, internal/hostrun/edit_integration_test.go, internal/hostrun/import_integration_test.go, manual/import-edit.md
- **Depends on:** none
- **Architecture:** Components, Decisions, Test commands
- **Done when:** `writeTemp` under a 256-byte `RLIMIT_FSIZE` (child process) leaves an empty folder. For `--edit` and `--import`, a save error gives exit 125 with `not saved, your text is in <path>`, and the file at that path holds the whole draft. A text over 1 MiB skips the prompt and keeps the draft. The unchanged-edit, declined-import, empty-text and interrupted-edit cases still work. `manual/import-edit.md` no longer says "never lost" and gives the recovery text and the message, and a test checks it.

### 02-menu-signal
- **Status:** to do
- **Goal:** After a menu signal, wait a bounded time (B). Make the `runKeys` test writers stop at cleanup and add `parseKey` cases (F3). Fix the comment in `internal/term` (F2).
- **Touches:** internal/hostrun/hostrun.go, e2e/entrypoint_test.go, internal/menu/menu_test.go, internal/term/relay.go, manual/entrypoints.md, manual/exit-codes.md
- **Depends on:** 04-mount-hint
- **Architecture:** Components (menu), Test commands
- **Done when:** In the e2e test, ignored `SIGHUP` and `SIGINT` end masen within 3 seconds with the terminal restored, either by the signal or with 129 or 130. The default dispositions keep their stricter checks. `go test -count=20 ./internal/menu` passes, and no test writer sleeps after cleanup. Both manual pages describe the 128+N exit.

### 03-errors
- **Status:** to do
- **Goal:** Make save and run give the same first error: the profile path on check errors (C1), the first YAML issue as `line N: unknown profile field "x"` (C2), and the prompt answer on its own line when input is not a terminal (C3).
- **Touches:** internal/hostrun/hostrun.go, internal/hostrun/session.go, internal/profile/load.go, tests next to them, manual/import-edit.md, manual/exit-codes.md
- **Depends on:** 01-save-draft, 02-menu-signal
- **Architecture:** Overview (exit codes), Components, Rules
- **Done when:** The FEEDBACK C checks pass: an unchanged import with piped `y`, `n` and EOF; two unknown fields; a reserved `HOME`. The saved line without `; saved` equals the run line. A wrong `--port` on the command line names no profile path. The fallback for other YAML type errors has a test. The manual quotes the new messages and the softer scripting advice for exit 125, and a test checks them.

### 04-mount-hint
- **Status:** to do
- **Goal:** For a missing directory, the hint says `create the directory` and gives no unquoted `mkdir -p` (F4).
- **Touches:** internal/spec/build.go, internal/spec/build_test.go, manual/mounts.md, manual/exit-codes.md
- **Depends on:** none
- **Architecture:** Components (spec), Rules
- **Done when:** A path with a trailing slash gives `create the directory`, and a path without one keeps `create it`. Both manual pages quote the example with `missing files/`, and the test that reads `manual/exit-codes.md` passes.
