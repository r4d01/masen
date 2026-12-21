# Everyday usability

## Why
Daily work has small obstacles. A narrow menu can show two names that look the same. A usage error is hidden in the full help. Some manual examples fail when you do them as written. This feature removes these obstacles.

## Design
- Follow `docs/FEEDBACK.md` G2, G3 and D. Its code and text are proposals: check them against the current code. Run-time expansion, `--import` from a folder and `--inspect` changed much since the review.
- **Menu (G2):** before raw mode, if a full name with its marker does not fit the width, masen refuses the menu. The error lists up to ten names (`and N more`) and gives `masen --inspect` to see all names. Descriptions are cut first. If the names fit but the footer does not, use a shorter footer. masen never starts a program from a menu with cut names.
- **Usage (G3):** `--help` starts with two working examples for a folder without a profile. A usage error prints one short line with a correction, not the full help: no program and no profile, `--mount` or `--port` without a value, an unknown option. Errors go to stderr with exit 125. Arguments after the program still go to the program.
- **Manual (D):** fix only what is still wrong:
  - The `ports.md` example uses host port 3000 two times.
  - Edit and import outcomes go into one table in `import-edit.md`, and `exit-codes.md` links to it.
  - Fix the README sentence "grants no access", the `mounts.md` sentence that only `--edit` writes, and the two `install.md` statements (file overlays, sandboxing the masen checkout).
  - The recipes use variables in place of `-home-you-src-myproject` and `/run/user/1000/wayland-0`.
  - In each command block that has several import sources, only one command runs. The other sources are comments.
  - Remove "expanded" from the 1 MiB text in `import-edit.md`.
- New and changed text uses ASD-STE100. Each message is quoted in `README.md` or its `manual/` page, and a test checks it.

## Out of scope
- New options or profile fields.
- A save message does not point to `masen --inspect` (the user decided).

## Tasks

### 01-menu-fit
- **Status:** to do
- **Goal:** Refuse a menu whose names do not fit, and use a shorter footer when only the footer does not fit (G2).
- **Touches:** internal/menu/, internal/hostrun/hostrun.go, internal/hostrun/hostrun_test.go, manual/entrypoints.md
- **Depends on:** none
- **Architecture:** Components (menu, hostrun)
- **Done when:** Two names with the same first 27 characters at 32 columns cause a refusal before raw mode, with exit 125 and the names. A menu with 24 entries on 24 rows lists ten names, `and 14 more` and `masen --inspect`. A long description is cut and the menu shows. Normal selection at 80 columns works. The manual quotes the messages and a test checks them. `go test -count=20 ./internal/menu` passes.

### 02-manual
- **Status:** to do
- **Goal:** Correct the manual and README text that is still wrong (D1–D4).
- **Touches:** README.md, manual/ports.md, manual/import-edit.md, manual/exit-codes.md, manual/mounts.md, manual/install.md, manual/recipes.md, internal/spec/ports_test.go, internal/profile/manual_examples_test.go
- **Depends on:** none
- **Architecture:** Components (README, manual), Rules
- **Done when:** A test parses the `ports.md` profile together with `--port 3000` and gets no error. `import-edit.md` has one outcome table, and `exit-codes.md` and the README link to it. The recipe examples decode and expand to `/run/user/1234/wayland-1` for UID 1234 and `WAYLAND_DISPLAY=wayland-1`. No import block runs two imports.

### 03-usage-hints
- **Status:** to do
- **Goal:** Show examples first in `--help`, and show short hints in place of the full help for usage errors (G3).
- **Touches:** internal/hostrun/flags.go, internal/hostrun/flags_test.go, internal/hostrun/hostrun_test.go, manual/usage.md, manual/exit-codes.md, README.md
- **Depends on:** 01-menu-fit, 02-manual
- **Architecture:** Components (hostrun), Rules
- **Done when:** Each of the four usage errors prints one line with its correction, without the help text, with exit 125. `--help` prints the examples first on stdout with exit 0. `masen echo --mount .:ro` still passes `--mount .:ro` to `echo`. The manual quotes the messages and a test checks them.

### 04-import-inspect
- **Status:** to do
- **Goal:** Give a message that also names folders when an `--import` path does not exist. In `--inspect`, keep the "Ports:" section of the summary and remove the separate "Planned port:" lines.
- **Touches:** internal/source/, internal/hostrun/import.go, internal/hostrun/import_integration_test.go, internal/hostrun/hostrun_test.go, internal/summary/, e2e/inspect_test.go, manual/import-edit.md, manual/usage.md, manual/ports.md
- **Depends on:** 03-usage-hints
- **Architecture:** Components (source, summary, hostrun)
- **Done when:** `masen --import ~/src/no-such-folder` gives a message that names both a template and a folder as possible sources, and a test checks the manual quote. `--inspect` shows each port only in the "Ports:" section and prints no "Planned port:" or "Planned ports:" line. The last line is still "No ports opened. No program started." The G4 checks in `e2e/inspect_test.go` pass.
