# Review of db9765f: input for the planner

Source: `docs/FEEFBACK.md` (sections §1–§10, line numbers refer to db9765f). Read it for the details; this file groups its findings into features, orders them and names the constraints. Architecture references are to `docs/ARCHITECTURE.md`.

Verified against the code: §1 (menu has no signal handling; a lone `0x1b` at the end of a read cancels), §2 (`spec.Check` gets only home and never compares relative with absolute entries), §5 (`profile.validAllow` and `spec.ParseAllow` are separate parsers), §3 (`parsePortAddr` uses `strings.Trim`; `decodeEntrypoint` accepts `""` and NUL), §4 (`chooseProgram` says "in the profile" for every miss), §10 (`load.go` "feature 033" comment; Makefile `test` uses `-race`). Not re-run: the reproductions themselves.

## Order

1. menu-terminal, 2. profile-validation, 3. input-errors, 4. profile-save, 5. simplify, 6. test-hygiene, 7. user-docs.

The review asks for the terminal bug first, then consistent validation. Input errors build on the single validation owner. Docs come last so they describe final behaviour and quote final error messages. Pull test-hygiene forward if the shared-port or developer-profile tests cause flaky runs.

Coordination: §2 and §5 both change `spec` (one feature). §3, §4 and §9 all touch the README; error messages are quoted in the README and checked by tests, so features 3 and 4 update their quotes in place and feature 7 moves each to the `manual/` page for its topic.

## 1. menu-terminal (§1, §7 run.go bullet)

- Signals registered before raw mode; on a signal wake the reader, clear, restore, then handle the signal; no reader left on stdin. Architecture: *Components, `internal/menu`*.
- Decode escape sequences across reads with a bounded wait for a lone Esc; both arrow encodings; new footer text.
- Narrow screens, wide characters, screen height.
- `run.go`: defer the idempotent `relay.Stop` right after start; align signal registration with raw mode; fix the `forward.Listen(nil)` comment.
- Tests: chunked reader; subprocess on a pseudo-terminal comparing terminal settings before and after Enter, Esc, Ctrl-C, EOF, TERM, HUP.

## 2. profile-validation (§5, §2)

- First a table test of today's accepted and refused values (§5.1), so behaviour changes are deliberate.
- `spec` becomes the only owner of mount, port, allow and env value rules; `profile` keeps YAML shape, order, duplicates and line numbers and calls `spec` per value. Architecture: *Decisions, `spec` is the shared core*.
- Extract path expansion, refusal and duplicate checks from `Build`; save and run use the same function with the project folder and origins (CLI conflicts too). Check profile-folder overlap before importing. Architecture: *Decisions, a saved profile is accepted by the next run*.
- Optionally here (same file): group `build.go`'s parallel slices per mount (§7).
- `--edit` must still open and repair invalid content. Proxy keeps request matching (§5.3).

## 3. input-errors (§3, §4 errors and mount hints)

- Entrypoint command: refuse empty executable and NUL, with YAML line; keep empty later arguments.
- Ports: exactly the three forms, one bracket pair for IPv6, no empty components; same guidance for both families. Same cases at load, save and `--port`.
- `--entrypoint`: distinguish no profile, no entrypoints, unknown name; list a bounded number of names, also for noninteractive selection. Summary names the selected entrypoint, never its arguments.
- Mount hints: name the recognised suffixes, suggest `masen --edit` for profile entries, no `mkdir -p` for files, sockets or devices.
- Each task updates help, template comments, README quotes and tests together.

## 4. profile-save (§8, §6 `Original.mode`)

- Share the checked read between `load`, `readForEdit` and `save`; drop the repeated `checkFolders`; invalid YAML stays editable.
- Separate writing from publishing; after a post-publication error (directory open or sync) say that the new file is in place. Document the real conflict window. Test failures before and after publication.
- Remove `Original.mode`. Keep conflict copies, permissions, no-follow and exclusive creation (*Decisions, the editor runs ... on a private 0600 copy*).

## 5. simplify (§6, §7)

- Dead code and test-only state, one group per task: `AllowList.Match`, `EnvVar.From`/`EnvSource`, `rootFS.root` into a test `fsys`, inline `control.Sandbox.send`. Keep the exceptions §6 lists.
- `flags.go`: `FlagSet.Func` for repeated mounts and ports, `fs.NFlag()` for the visited map.
- `checks.go`: pass the project once plus distinct writable sources; the project stays protected with `.:ro` and `.:overlay`.

## 6. test-hygiene (§10)

- `TestRunStubsReturn125` with a temporary home and project; no fixed host port 3000 in `hostrun_test.go`; close `c.Files` in the fake runner. Architecture: *Test commands*.
- Makefile: `test` without `-race`, `build` with the static flags (*Components, `Makefile`*).
- Misleading comments in `wire.go`, `sandboxinit.go`, `types.go`, `import.go`. Those in `spec/check.go` and `profile/load.go` disappear in features 2 and 4; check they are gone.

## 7. user-docs (§9, §4 starter, README corrections table)

- README as a 100–150 line quick start: purpose, prerequisites, warning (including `.git`), install with the real URL, `masen true`, `masen --mount .:ro ls`, one minimal `[echo, hello]` template, import, run by name, edit.
- Split the reference into `manual/`, one page per topic: `profiles.md`, `mounts.md` (including devices), `ports.md`, `network.md` (allowlist, refused requests, ssh), `entrypoints.md`, `import-edit.md`, `exit-codes.md` (exit codes and error catalogue), `threat-model.md`, `recipes.md` (*Components, `README.md`*). Each page stands alone; the README links to each one. Keep a risk next to every example that grants access.
- Apply the corrections table on the page each one belongs to, including the 125 note and `TestExitCodesAfterStarted`.
- One task per group of pages, so tasks stay small: README plus links; profiles, mounts, ports; network, threat model; entrypoints, import and edit, exit codes; recipes plus the documentation test.
- Starter stays the complete example, presented as the advanced choice after stating that every entrypoint shares every grant.
- Replace the documentation test: check the starter's expanded result, parse the README's minimal example and every YAML example in `manual/`, drop prose and comment-order checks. Error-message tests point to the page that quotes the message.

## Open questions (need a user decision)

1. **Wide characters in the menu (§1):** proper column widths need a width table. A new module (`golang.org/x/text/width`) needs a decision under *Tech stack*; alternative: a small own table, or treat every non-ASCII rune as two columns when cutting.
2. **`--mount .env:rww` (§4):** the review keeps an unknown suffix as part of the path. Alternative: refuse a last `:suffix` that is not a mode unless the path exists. Which?
3. **Exit 125 (§9):** the review only documents that a program can itself exit 125. Changing the code (e.g. a distinct marker) would change the vision's decision and needs the product-manager.
4. **Minimal template (§4, §9):** ship it as `templates/minimal.yaml.tmpl` (importable by URL, testable like the starter) or only in the README?
5. **Conflict window in save (§8):** document only (review), or close it, e.g. publish with `link` plus a final identity check where possible?
6. **CLAUDE.md** (user's file): "Error messages are quoted in the README" becomes "in the README or the relevant `manual/` page" after feature 7; its test commands differ from the architecture (integration `./internal/...`, e2e without `-count=1`).
