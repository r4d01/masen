# User docs

## Why
The README is about 700 lines, and a new user has to dig through repeated explanations and error transcripts to find a working path. A short quick start, plus one standalone `manual/` page per topic, gets someone from install to a first named run quickly. Every risk stays next to the example it applies to.

## Design
- **README** (100–150 lines) is a quick start: purpose, Linux prerequisites, the warning (including that the program can change `.git`). Install from `https://github.com/r4d01/masen.git`, create `~/.local/bin`, check PATH, keep the binary outside project folders. Then `cd` into a project, `masen true`, `masen --mount .:ro ls` and what to look for in the summary; the minimal template, import, the unchanged-template prompt, plain `masen`, `--entrypoint hello`, `--edit`. Flags precede the program; the summary does not pause for approval. Links to each `manual/` page. The book quote and the name history move to the end.
- **`templates/minimal.yaml.tmpl`**: credential-free, one entrypoint `hello: [echo, hello]`; the README shows it verbatim.
- **`manual/`**, one standalone page per topic: `profiles`, `mounts` (with devices), `ports`, `network` (allowlist, refused requests, ssh), `entrypoints`, `import-edit`, `exit-codes` (codes and error catalogue), `threat-model`, `recipes`. A risk next to every example that grants access. Each README correction from the review goes on its page; 125 is added to `TestExitCodesAfterStarted`.
- **Starter**: the advanced choice in `recipes.md`, after stating that every entrypoint shares every mount, env grant and allowed host.
- **Quotes**: each error message is quoted on its topic's page; the README keeps only quick-start messages (e.g. the warning). Tests reading README.md for a moved quote read that page; comments saying "the README quotes" name the page.
- **Doc test**: the starter test checks the expanded result only (no README lookup, prose or comment order); a test checks the README block equals the minimal template, imports the template, and parses every YAML example in `manual/`.

## Out of scope
- Changes to masen's behaviour or error wording: the pages describe things as they are; only tests and comments pointing to a quote change.
- A distinct marker for masen's own failures: the docs only say a program can itself exit 125 (needs the product-manager).
- Closing the conflict window in save: documented, fixing it is a separate feature.
- More starter templates and hand-checking Claude Code or Codex: their recipes stay marked unverified.
- The CLAUDE.md wording (the user's file, handled at merge).
- A generated man page or docs website: plain Markdown in the repo.

## Tasks
Tasks 01–04 add `manual/` pages from the current README and leave README.md unchanged; 05 rewrites it.

### 01-profiles-mounts-ports
- **Status:** to do
- **Goal:** `manual/profiles.md`, `manual/mounts.md` (with devices) and `manual/ports.md`, with the review's corrections: schema with `ports`, empty profiles accepted, `env` holds names but entrypoint arguments can hold literal values (keep secrets out), `"~": ro` with its warning, literal `$HOME` not expanded, overlay version check vs `--bind-data` for files, the three port forms and uniqueness.
- **Touches:** manual/profiles.md, manual/mounts.md, manual/ports.md, internal/summary/summary_test.go
- **Depends on:** none
- **Architecture:** Components, Test commands
- **Done when:** each page stands alone with a risk next to every granting example; the dev-mount notes are quoted in `mounts.md` and the test comment names it; all test commands pass.

### 02-network-threat-model
- **Status:** to do
- **Goal:** `manual/network.md` (allowlist, refused requests, ssh and `known_hosts`) and `manual/threat-model.md`, qualifying the shared-IP claim, stating that the proxy checks the CONNECT destination, and placing the domain-fronting limit beside it.
- **Touches:** manual/network.md, manual/threat-model.md
- **Depends on:** none
- **Architecture:** Overview, Decisions
- **Done when:** both pages stand alone with a risk next to every granting example; all test commands pass.

### 03-entrypoints-import-exit
- **Status:** to do
- **Goal:** `manual/entrypoints.md`, `manual/import-edit.md` and `manual/exit-codes.md` (codes and error catalogue): help goes to stdout, declining an unchanged import exits 0, declining a retry exits 125, a program can itself exit 125, import creates and edit replaces.
- **Touches:** manual/entrypoints.md, manual/import-edit.md, manual/exit-codes.md, internal/menu/menu_test.go, internal/hostrun/edit_integration_test.go, internal/hostrun/run_integration_test.go
- **Depends on:** none
- **Architecture:** Overview, Components, Test commands
- **Done when:** the menu refusal and footer are quoted in `entrypoints.md` and the sync error in `import-edit.md`, and their tests read those pages; `TestExitCodesAfterStarted` covers 125; all test commands pass.

### 04-recipes
- **Status:** to do
- **Goal:** `manual/recipes.md` with the starter as the advanced choice, after stating that every entrypoint shares every mount, env grant and allowed host; Claude Code and Codex stay marked unverified.
- **Touches:** manual/recipes.md, internal/profile/starter_template_test.go, a new test file in internal/profile/
- **Depends on:** none
- **Architecture:** Components, Test commands
- **Done when:** the starter test checks the expanded result only (no README lookup, prose or comment order); a test parses every YAML example in `manual/*.md`; all test commands pass.

### 05-readme
- **Status:** to do
- **Goal:** the README as a quick start per *Design*, with `templates/minimal.yaml.tmpl` and links to every `manual/` page.
- **Touches:** README.md, templates/minimal.yaml.tmpl, a new test file in internal/profile/, internal/summary/warning.go
- **Depends on:** 01, 02, 03, 04
- **Architecture:** Components, Test commands
- **Done when:** README is 100–150 lines with no reference content left that a page covers; a test imports the minimal template and checks the README block equals it; no test reads a quote the README no longer has; all test commands pass.
