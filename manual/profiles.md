# Profiles

A profile is one YAML file under `~/.config/masen/`. It holds mounts, the network allowlist, the names of environment variables to pass, exposed ports and named commands. Create it with `masen --import` and replace it with `masen --edit`. A run only reads profiles: it never creates, changes or mounts them, and nothing of a profile is visible inside the sandbox unless you mount it (`ro` or `overlay` only).

## Where it lives

- There is one profile per folder: `~/.config/masen/project-<hash>.yaml`, where `<hash>` is the first 32 hex characters of the SHA-256 of the current folder's absolute physical path.
- If the file does not exist, masen runs with the defaults (the current folder, no extra mounts, no network, no extra environment) and the summary prints the path it expected.
- `$HOME` must be absolute. `XDG_CONFIG_HOME` is not used.
- `masen --import` adds the first line `# masen profile for <folder>`, which names the folder the profile belongs to.
- To move a profile with its folder, run `masen true` in the new folder: it prints the expected path. Rename the file to that, then fix the first line with `masen --edit`. Or import the template again in the new folder.

## Format

```yaml
mounts:                 # path -> mode: hide | ro | overlay | rw | dev (ro if empty)
  ~/go/pkg/mod: ro
  ~/.cache/go-build: overlay
  .env: hide            # relative paths are relative to the current folder
allow:                  # host names or IP literals, optional ":port"
  - proxy.golang.org
  - "github.com:22"
env:                    # names of host variables to pass in, never values
  - GOFLAGS
ports:                  # TCP ports opened on the host, see ports.md
  - "3000"
entrypoints:            # optional named commands
  - name: build
    command: [go, build, ./...]
    description: Build everything
```

Risk: every line grants something. `mounts` shows host files, `allow` opens the network to those hosts, `env` hands over the variables' values, `ports` lets the host reach the program. Read the summary before each run.

All keys are optional. An empty profile, or one that holds only comments, is accepted and gives the defaults.

The file must be exactly one YAML document. These are errors, and masen does not start:

- unknown fields;
- an invalid mount mode;
- two mount entries for the same path, after expanding `~`, resolving relative paths and cleaning (so `~/x` and `/home/you/x` clash);
- the same path in the profile and on the command line;
- an `env` entry naming a variable masen sets itself: `HOME`, `MASEN`, `HTTP_PROXY`, `HTTPS_PROXY`, `http_proxy`, `https_proxy`, `NO_PROXY`, `no_proxy`, `NODE_USE_ENV_PROXY`.

A name under `env` that is not set on the host is skipped and shown as `(unset)` in the summary.

## Secrets

`env` holds names only; the values come from your shell at run time and are never written to the profile. Entrypoint arguments are different: they are stored as written, so `command: [tool, --token, abc123]` saves the token in the file. Keep secrets out of commands. Pass them with `env` instead.

## Entrypoints

`entrypoints` is a list. Each entry has:

- `name` (required): letters, digits, `.`, `_` and `-`; unique in the list.
- `command` (required): a non-empty list of strings. The first element (the program) is not empty and no element contains a NUL character; later arguments may be empty. It runs without a shell, like `masen PROGRAM ARGS...`, so `$(...)`, `~` and globs are not expanded. There is no `env:` map: put fixed variables into the command, as in `[env, DISABLE_AUTOUPDATER=1, claude]`.
- `description` (optional): a string.

A wrong entry is a profile error (exit 125) that names its line, for example `line 4: entrypoint name "a" is listed twice`. It is checked on every run and when `--edit` or `--import` saves.

Every entrypoint shares every mount, env grant and allowed host of the profile.

## Required permissions

Every refusal names the path and the fix. masen refuses a profile that:

- is a symlink (replace it with a regular file),
- is not a regular file,
- has more than one hardlink (remove the extra hardlink),
- is not owned by you (`chown $USER ~/.config/masen/project-<hash>.yaml`),
- is writable by group or others (`chmod go-w ~/.config/masen/project-<hash>.yaml`),
- is larger than 1 MiB.

Mode 0644 or stricter is accepted. `~/.config/masen`, `~/.config` and `$HOME` itself (those that exist) must be owned by you and not writable by group or others (`chmod go-w ~/.config/masen`, and so on). Folders above `$HOME` are not checked. With a umask of 002 you need a one-time `chmod`.

masen also refuses to start when `~/.config/masen/` (existing or not) overlaps the current folder or an `rw` mount, in either direction: for example `--mount ~/.config:rw`, or running from `~/.config`. Otherwise the program could write the configuration for its next run, or for other projects. Mount it `ro` or `overlay` instead if you must expose it. Risk: `ro` shows every project's allowlist and mounts to the program.

## Folders masen refuses to start in

The home folder and every folder above it, `/`, `/usr`, `/etc`, `/proc`, `/dev`, `/sys`, `/run` and `/tmp` itself. Work in a project folder below your home. The check uses the physical path, with symlinks resolved.
