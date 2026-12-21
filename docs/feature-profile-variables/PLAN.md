# Profile variables, import and inspect

## Why
A profile keeps its `${masen.*}` variables, so it works in another folder after a move or a copy, and new profiles can come from another folder. `masen --inspect` shows what a run gets without starting anything. One preparation step for save, run and `--inspect` makes sure the three cannot disagree.

## Design
- Follow `docs/FEEDBACK.md` E1–E3 and G1, G4. Its code is a proposal: check it against the current code.
- **Variables:** `internal/profile` expands them after the strict YAML decode, on every load (run, `--inspect`, check after a save). It expands only mount paths and entrypoint commands. `allow`, `ports`, `env`, entrypoint names and descriptions stay as written. It never expands host environment variables. Each value is scanned once, from left to right. An unknown or unclosed variable, or a bad `$WAYLAND_DISPLAY`, is an error with the profile path and line, exit 125, and `masen --edit` can fix it.
- The YAML-character rule on `${masen.WorkingDirectory}` and the comment rule go away. `${masen.WaylandDisplay}` keeps only its rule against `/`, `.`, `..` and control characters.
- **Import:** it copies the source text and does not expand it. The first line becomes `# masen profile for <folder>`: an existing first line that starts with `# masen profile for ` is replaced, never added a second time. A source is a local `.yaml.tmpl` file, an `https://` URL, or a folder. A folder must have a masen profile with the same file checks as a run, or masen refuses it. The checks, the prompt and the outcomes are the same for all sources.
- **Inspect:** `masen --inspect [--mount ...] [--port ...]` does the normal load, checks and mount resolution and prints the full summary. Then it prints all entrypoint names (no command arguments, no env values) and the ports labelled "planned". It shows no menu, builds no bwrap arguments, opens no ports and starts no program. It refuses a program and `--entrypoint`. Without a profile it shows the defaults.
- **G1:** the summary of a run and of `--inspect` ends with one line: mode of the project mount first, then the physical folder, the profile status and the selected entrypoint (if one is selected).
- Existing profiles hold expanded values. They stay valid, and masen has no migration code.
- New comments, messages and manual text use ASD-STE100. Each message is quoted in `README.md` or its `manual/` page, and a test checks it.

## Out of scope
- G2, G3 and D: feature `everyday-usability`.
- Rewriting existing comments in ASD-STE100: feature `ste-comments`.
- Whether a save message points to `masen --inspect` (in `docs/IDEAS.md`).

## Tasks

### 01-mount-entry
- **Status:** to do
- **Goal:** Decode mounts directly into `spec.MountEntry` and remove `profile.Mount` and `specMounts` (E1). The example tests also resolve the mounts for a project folder (E3).
- **Touches:** internal/profile/profile.go, internal/hostrun/hostrun.go, internal/hostrun/checks.go, tests next to them, internal/profile/*_template_test.go, internal/profile/manual_examples_test.go
- **Depends on:** none
- **Architecture:** Components (profile, spec), Decisions
- **Done when:** `profile.Mount`, `specMounts` and `TestSpecMounts` no longer exist. The starter, minimal and manual examples pass `spec.ResolveMounts` for a project folder. `mounts: {x: ro, ./x: rw}` and `mounts: {/proc: ro}` are refused. All tests pass.

### 02-variables
- **Status:** to do
- **Goal:** Expand variables on every load, only in mount paths and entrypoint commands, with line numbers. `--import` copies the text without expansion and replaces the header.
- **Touches:** internal/profile/ (import.go, load.go, profile.go, entrypoints.go, tests), internal/hostrun/import.go, internal/hostrun/session.go, manual/import-edit.md, manual/profiles.md, manual/recipes.md, README.md
- **Depends on:** 01-mount-entry
- **Architecture:** Overview (Variables), Components (profile), Decisions
- **Done when:** After an import, the saved profile keeps the variables as written. A run in another folder (UID 1234, `WAYLAND_DISPLAY=wayland-1`) gets that folder's paths and `/run/user/1234/wayland-1`. A folder path with `#`, `:` or `"` works. A variable in a comment, `allow` or `env` stays literal. An unknown variable in a mount path gives the profile path, the line and exit 125, on save and on run. A source whose first line is already a header gets exactly one header. The manual states that copied literal paths stay as written and that the Claude session folder may not exist yet in the new folder.

### 03-prepare
- **Status:** to do
- **Goal:** One preparation step in `spec` checks the profile's values once and keeps the parsed result. Save, run and `--inspect` use it. A run merges `--mount` and `--port` into it (E2). Rewrite the comments of `checkProfile` and `profile.Profile` (F2).
- **Touches:** internal/spec/, internal/profile/profile.go, internal/hostrun/hostrun.go, internal/hostrun/checks.go, internal/hostrun/session.go, tests next to them
- **Depends on:** 02-variables
- **Architecture:** Components (spec, profile, hostrun), Decisions (one preparation step)
- **Done when:** Allow, ports and mount destinations are parsed only once for each load. The errors come in the same order as before. The FEEDBACK E2 checks pass: `env: [HOME]` still wins over a duplicate mount, a missing tool still lets you save, a duplicate from `--mount` names both origins, and the proxy defaults for HTTP and CONNECT do not change.

### 04-import-folder
- **Status:** to do
- **Goal:** `masen --import <folder>` copies the profile of that folder, after the same file checks as a run. A folder without a profile is refused.
- **Touches:** internal/hostrun/import.go, internal/hostrun/flags.go, internal/source/, internal/profile/edit.go or load.go (only to export the checked read), e2e/import_test.go, manual/import-edit.md, manual/usage.md
- **Depends on:** 02-variables
- **Architecture:** Components (source, hostrun), Rules
- **Done when:** An import from a folder with a profile gives the same text with the header replaced, and the same prompt and outcomes as a file. A folder without a profile, a profile that fails the file checks (for example a group-writable one), and a missing path are refused with exit 125. The messages, including the new `--import needs ...` text, are quoted in the manual and tested.

### 05-inspect
- **Status:** to do
- **Goal:** Add `masen --inspect` and the last summary line (G1, G4).
- **Touches:** internal/hostrun/ (flags.go, hostrun.go, run.go), internal/summary/, e2e/, manual/usage.md, manual/entrypoints.md, manual/ports.md, README.md
- **Depends on:** 03-prepare, 04-import-folder
- **Architecture:** Overview (host side), Components (hostrun, summary)
- **Done when:** The FEEDBACK G4 checks pass: an occupied host port stays untouched, all 24 names are shown, and the marker file of a single entrypoint is not created. `--inspect` with a program or `--entrypoint` is a usage error with exit 125. `--mount` and `--port` show up in the summary and in the planned ports. Without a profile, `--inspect` shows the defaults. The G1 checks pass (root and subfolder, `.:ro`, `.:overlay`, `NO_COLOR=1`). The help text and the manual are updated and tested.
