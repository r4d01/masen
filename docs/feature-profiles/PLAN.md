# Profiles

## Why
Today every entrypoint gets all grants of the project file. So `vscode` can read the Claude Code credentials. Named profiles let each entrypoint get only the access that it needs.

## Design
- **Terms:** "working directory" (was "project folder"), "project file" (was "profile"), "profile" (one item of `profiles`). Use "directory", never "folder". The summary line is `Working directory ro <path> ...`. The `--import` first line is `# masen project file for <directory>`. The page `manual/profiles.md` keeps its name.
- **Format:** top-level `mounts`, `env`, `allow`, `ports`, `profiles`, `entrypoints`. A profile has `name`, `mounts`, `env`, `allow`, `ports`, and no `use`. An entrypoint has `name`, `command`, `description`, `use`. The decode refuses a duplicate profile name and an unknown `use` name, with a line number.
- **Merge:** `spec.Prepare` takes labelled sources in order: the top level, then the profiles of `use`. Identical entries merge. A different mode for the same destination, or a different value for the same host port, is an error that names both sources (`top level`, `profile NAME`, `command line`). `spec.Origin` carries the profile name. A `--mount` or `--port` identical to a project-file entry merges.
- **Choice:** `masen PROGRAM` gets only the top level. There is no `--use` option and no default profile. A save prepares the top level and every entrypoint. The summary shows each grant with its source.
- **Inspect:** `--inspect` prints the top-level summary and one line for each entrypoint with its `use` list. `--inspect --entrypoint NAME` prints the same summary as a run of NAME.
- **Partial state:** after 02, a project file can hold profiles, but no run uses them until 04.

## Out of scope
- A `--use` option, a default profile, and profiles that use other profiles.
- Backward compatibility for old project files or messages.

## Tasks

### 01-rename
- **Status:** done
- **Goal:** Move `internal/profile` to `internal/project` (type `Profile` becomes `File`). Change the terms in all text: messages, help text, templates, README, `manual/`, comments and tests. No behaviour changes.
- **Touches:** internal/, cmd/, templates/, README.md, manual/, e2e/
- **Depends on:** none
- **Architecture:** Components, Rules, Test commands
- **Done when:** `grep -rin folder` in these paths finds no text; "profile" names no file; all test commands pass.

### 02-decode
- **Status:** done
- **Goal:** Decode `profiles` and the entrypoint `use` list into `File`, `Profile` and `Grants`.
- **Touches:** internal/project/, manual/profiles.md
- **Depends on:** 01-rename
- **Architecture:** Components (project), Rules
- **Done when:** tests show the decode of profiles and `use`; a duplicate profile name, an unknown `use` name and a `use` in a profile are refused with a line number; the manual quotes each new error.

### 03-merge
- **Status:** done
- **Goal:** Make `spec.Prepare` merge labelled sources and refuse conflicts that name both sources. Show the source of each grant in the summary.
- **Touches:** internal/spec/, internal/summary/, the `Prepare` call in internal/hostrun/, manual/mounts.md, manual/ports.md, manual/usage.md
- **Depends on:** 01-rename (can run at the same time as 02-decode)
- **Architecture:** Overview (Grants), Components (spec, summary), Decisions
- **Done when:** tests show the merge of identical entries, both conflict errors with both sources, an identical `--mount` and `--port` that merge, and the source labels in the summary; the manual quotes the changed messages.

### 04-entrypoints
- **Status:** to do
- **Goal:** Prepare the top level and every entrypoint on save. Run an entrypoint with its profiles. Add the two `--inspect` forms. Show the source of each allow entry and env name, as for mounts and ports. Remove the `spec.Prepare` wrapper and call `spec.PrepareSources` in its place.
- **Touches:** internal/hostrun/, internal/spec/, internal/summary/, internal/project/ (`Prepare` calls), manual/profiles.md, manual/entrypoints.md, manual/usage.md, e2e/
- **Depends on:** 02-decode, 03-merge
- **Architecture:** Overview (Host side, Grants), Components (hostrun), Decisions (one preparation step)
- **Done when:** a save refuses a conflict in any entrypoint; an e2e test shows that an entrypoint gets its profiles and `masen PROGRAM` gets only the top level; `--inspect --entrypoint NAME` prints the run summary; the summary and `--inspect` show `top level`, `profile NAME` or `command line` for each allow entry and env name; no code calls `spec.Prepare`; the manual has no "every entrypoint shares every mount" text.

### 05-templates
- **Status:** to do
- **Goal:** Split the starter template into profiles, so each entrypoint gets only its own credentials. Update `manual/recipes.md`.
- **Touches:** templates/, manual/recipes.md, internal/project/starter_template_test.go
- **Depends on:** 04-entrypoints (both change the `Prepare` calls in starter_template_test.go)
- **Architecture:** Components (templates, README), Rules
- **Done when:** the template test prepares every entrypoint; `vscode` gets no Claude Code credentials; `manual/recipes.md` has no "every entrypoint shares every mount" text.
