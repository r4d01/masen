# Input errors

## Why
Some malformed entries are saved today and only fail later, at run time: an empty or NUL entrypoint command, ports like `::3000` or `[[::1]:8080:3000`. Others fail with advice that points the wrong way: "in the profile" when there is no profile, `mkdir -p` for a missing file, or `.env:rww` treated as a path. This feature refuses bad commands, ports and `--mount` values when they are entered. Each error names the valid forms and the next step, such as the valid modes, the available entrypoint names or `masen --edit`, so a user can recover using only stderr and `--help`.

## Design
- **Commands:** an entrypoint command needs a non-empty executable; NUL in any element is refused, with the YAML line. Empty later arguments stay allowed.
- **Ports** (`spec.ParsePort`, shared by load, save and `--port`): exactly `PORT`, `HOSTPORT:PORT` or `ADDRESS:HOSTPORT:PORT`; no empty part; IPv6 needs exactly one bracket pair. Every error lists the three forms with an IPv4 and an IPv6 example. Loopback stays the default; a repeated host port stays refused.
- **`--mount`** works like Docker's `-v`: split at the last colon; everything before it is the path, so paths may contain colons (`/data/a:b:ro` is `/data/a:b`, `ro`). If the part after the last colon is not a known mode (also empty, as in `/data/a:b:`, `.env:rww` or `/data/a:b`), it is an error listing hide, ro, overlay, rw and dev, with a hint that a path containing a colon needs an explicit mode (`PATH:ro`). A value without a colon is a path with the default mode.
- **Missing mount source:** the hint depends on the origin: fix `--mount`, or `masen --edit` for a profile entry. `mkdir -p` is suggested only for a path ending in `/`, never for files, sockets or devices.
- **`--entrypoint`:** separate errors for no profile, no entrypoints and an unknown name. Unknown names and noninteractive selection list at most 10 names, then "and N more". The summary gets an `entrypoint: NAME` line, never the command's arguments.
- Each message changes together with help, template comments, README quotes and tests.
- **Exit 125** stays masen's own error code (no vision change). Every masen error starts with `masen:`, including `masen does not run in …` and the `__init`/`__connect` usage lines. The README's exit-code text adds: "125 can also come from the program itself; masen's own errors always print a `masen:` line on stderr first."

## Out of scope
- README restructuring, `manual/` pages, the starter's place and a minimal template (feature user-docs).
- Changing the meaning of 125 or a separate marker for masen's errors (a vision decision).
- Accepting a `--mount` value whose last part is not a mode as a plain path.
- Profile save and publication (profile-save); cleanup of `flags.go` and `checks.go` (simplify).
- Menu display (menu-terminal, done).

## Tasks
Every task changes only its own README paragraphs, so 01, 02 and 04 can run in parallel.

### 01-commands
- **Status:** to do
- **Goal:** The profile refuses an entrypoint command with an empty executable or NUL in any element, naming the YAML line; empty later arguments stay allowed.
- **Touches:** internal/profile/entrypoints.go and its tests, README.md (its quotes)
- **Depends on:** none
- **Architecture:** Components, Test commands
- **Done when:** table tests cover `[""]`, `[echo, "\0"]` and `[echo, ""]`; importing an invalid command exits 125 with its line; the README quote matches.

### 02-ports
- **Status:** to do
- **Goal:** Ports accept exactly `PORT`, `HOSTPORT:PORT` and `ADDRESS:HOSTPORT:PORT`; every error lists the three forms with an IPv4 and an IPv6 example.
- **Touches:** internal/spec/ports.go and its tests, `--port` help in internal/hostrun/flags.go, templates/starter.yaml.tmpl (ports comment), README.md
- **Depends on:** none
- **Architecture:** Components, Test commands
- **Done when:** `::3000`, `127.0.0.1]:8080:3000` and `[[::1]:8080:3000` are refused at load, save and `--port`; `127.0.0.1:3000` and `[::1]:3000` get the same guidance; repeated host ports stay refused.

### 03-mounts
- **Status:** to do
- **Goal:** `--mount` is split at the last colon and an unknown mode is an error; missing-source hints depend on the origin, with `mkdir -p` only for a path ending in `/`.
- **Touches:** internal/hostrun/flags.go, internal/spec/build.go, internal/spec/types.go, their tests, README.md
- **Depends on:** 02-ports
- **Architecture:** Components, Test commands
- **Done when:** `.env:rww`, `/data/a:b` and `/data/a:b:` are refused with the modes and the `PATH:ro` hint; `/data/a:b:ro` mounts `/data/a:b`; a missing profile entry suggests `masen --edit`; a missing file gets no `mkdir -p`.

### 04-messages
- **Status:** to do
- **Goal:** Distinct `--entrypoint` errors with at most 10 names listed, an `entrypoint: NAME` summary line, the `masen:` prefix on every error, and the README sentence on exit 125.
- **Touches:** internal/hostrun/hostrun.go, internal/summary/, internal/sandboxinit/, internal/connect/, their tests, e2e/import_test.go, e2e/edit_test.go, README.md
- **Depends on:** none
- **Architecture:** Components, Test commands
- **Done when:** no profile, no entrypoints and an unknown name give different errors; 12 entrypoints list 10 names and "and 2 more", also without a terminal; the summary never shows arguments; every exit-125 message starts with `masen:`.
