# Project files

A project file is one YAML file under `~/.config/masen/`. It holds mounts, the network allowlist, the names of environment variables to pass, exposed ports, named profiles and named commands. Create it with `masen --import` and replace it with `masen --edit`. A run only reads project files: it never creates, changes or mounts them, and nothing of a project file is visible inside the sandbox unless you mount it (`ro` or `overlay` only).

## Where it lives

- There is one project file per directory: `~/.config/masen/project-<hash>.yaml`, where `<hash>` is the first 32 hex characters of the SHA-256 of the working directory's absolute physical path.
- If the file does not exist, masen runs with the defaults (the working directory, no extra mounts, no network, no extra environment) and the summary prints the path it expected.
- `$HOME` must be absolute. `XDG_CONFIG_HOME` is not used.
- `masen --import` adds the first line `# masen project file for <directory>`, which names the directory the project file belongs to.
- To move a project file with its directory, run `masen true` in the new directory: it prints the expected path. Rename the file to that, then fix the first line with `masen --edit`. The variables (see below) give the new directory its own paths. Paths that you wrote as literal text stay as written. For example, a line for Claude Code's session directory of the old working directory does not change: use `${masen.ClaudeCodeEscapedWorkingDirectoryPath}` in its place.

## Format

```yaml
mounts:                 # path -> mode: hide | ro | overlay | rw | dev (ro if empty)
  ~/go/pkg/mod: ro
  ~/.cache/go-build: overlay
  .env: hide            # relative paths are relative to the working directory
allow:                  # host names or IP literals, optional ":port"
  - proxy.golang.org
  - "github.com:22"
env:                    # names of host variables to pass in, never values
  - GOFLAGS
ports:                  # TCP ports opened on the host, see ports.md
  - "3000"
profiles:               # optional named sets of grants
  - name: git
    mounts:
      ~/.gitconfig: ro
    allow:
      - "github.com:22"
entrypoints:            # optional named commands
  - name: build
    command: [go, build, ./...]
    description: Build everything
    use: [git]          # profiles of this entrypoint
```

Risk: every line grants something. `mounts` shows host files, `allow` opens the network to those hosts, `env` hands over the variables' values, `ports` lets the host reach the program. Read the summary before each run.

All keys are optional. An empty project file, or one that holds only comments, is accepted and gives the defaults.

The file must be exactly one YAML document. These are errors, and masen does not start:

- unknown fields;
- an invalid mount mode;
- a repeated YAML key, for example two `mounts:` keys at one level (`mapping key "mounts" already defined at line 1`);
- two mount entries for the same path with different modes. masen expands `~`, resolves relative paths and cleans the paths first, so `~/x` and `/home/you/x` are the same path. Entries with the same path and the same mode merge. This is also true for the same path in the project file and on the command line;
- a null item in `env`, `allow` or `ports`, such as `~`, `null` or a bare `-`. masen reports `line 4: null item in a grant list. Remove the item or quote the name`. Remove the item. Quote a literal name such as `"NULL"`;
- an `env` entry naming a variable masen sets itself: `HOME`, `PWD`, `MASEN`, `HTTP_PROXY`, `HTTPS_PROXY`, `http_proxy`, `https_proxy`, `NO_PROXY`, `no_proxy`, `NODE_USE_ENV_PROXY`.

A name under `env` that is not set on the host is skipped and shown as `(unset)` in the summary.

## Variables

A project file can use four variables. masen expands them each time it reads the project file: on a run, and in the check after `--import` or `--edit` saves. The project file keeps the variables as written.

- `${masen.WorkingDirectory}`: the physical path of the working directory.
- `${masen.ClaudeCodeEscapedWorkingDirectoryPath}`: the name Claude Code gives that directory under `~/.claude/projects/`. It is the path with each character that is not an ASCII letter or digit replaced by `-`. masen does not create that directory. If the directory is new, Claude Code may not have made its session directory yet, and the mount is refused until you make it with `mkdir -p`.
- `${masen.UserID}`: your numeric user id.
- `${masen.WaylandDisplay}`: `$WAYLAND_DISPLAY`, or `wayland-0` when that is unset or empty. It is a socket name, for example in `/run/user/${masen.UserID}/${masen.WaylandDisplay}`. masen refuses a `$WAYLAND_DISPLAY` that contains a `/`, is `.` or `..`, or contains a control character.

masen expands the variables only in mount paths and in the strings of an entrypoint `command`. It expands them after it reads the YAML, so a directory name with `#`, `:` or `"` is safe. In a comment, in `allow`, `ports`, `env`, an entrypoint name or a description, a variable stays as written. Each value is read once from left to right: an inserted value is not read again. masen never expands environment variables of the host. There is no escape for `${masen.`.

A name that is not known, or a `${masen.` without a `}`, is a project file error (exit 125) with the project file path and the line. Use `masen --edit` to fix it:

```
masen: /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml: line 12: unknown variable ${masen.Foo}. Use one of: ${masen.WorkingDirectory}, ${masen.ClaudeCodeEscapedWorkingDirectoryPath}, ${masen.UserID}, ${masen.WaylandDisplay}
masen: /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml: line 12: ${masen. has no closing }
masen: /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml: line 4: cannot expand ${masen.WaylandDisplay}: WAYLAND_DISPLAY is "/x/y", not a socket name. Write the socket path in the project file instead
```

## Secrets

`env` holds names only; the values come from your shell at run time and are never written to the project file. Entrypoint arguments are different: they are stored as written, so `command: [tool, --token, abc123]` saves the token in the file. Keep secrets out of commands. Pass them with `env` instead.

## Entrypoints

`entrypoints` is a list. Each entry has:

- `name` (required): letters, digits, `.`, `_` and `-`; unique in the list.
- `command` (required): a non-empty list of strings. The first element (the program) is not empty and no element contains a NUL character; later arguments may be empty. It runs without a shell, like `masen PROGRAM ARGS...`, so `$(...)`, `~` and globs are not expanded. There is no `env:` map: put fixed variables into the command, as in `[env, DISABLE_AUTOUPDATER=1, claude]`.
- `description` (optional): a string.
- `use` (optional): a list of profile names. See Profiles.

A wrong entry is a project file error (exit 125) that names its line, for example `line 4: entrypoint name "a" is listed twice`. It is checked on every run and when `--edit` or `--import` saves.

## Profiles

`profiles` is a list. Each item has a `name` and the optional keys `mounts`, `env`, `allow` and `ports`. These keys have the same format as the top level. A profile cannot have `use`. A profile name has letters, digits, `.`, `_` and `-`, and it is unique in the list.

Each error is a project file error (exit 125) that names its line:

```
line 6: profile name "git" is listed twice
line 5: a profile cannot have use. Only an entrypoint has use
line 8: entrypoint "build" uses profile "gti", which is not in profiles
```

Other errors are `profiles must be a list`, `a profile must be a mapping`, `profile needs a name`, `profile name must be letters, digits, '.', '_' or '-'`, `profile field "name" is given twice` and `field "x" not allowed in a profile`. A wrong `use` list gives `entrypoint use must be a list of profile names`.

### What a run gets

The top level always applies. An entrypoint adds the profiles of its `use` list, in that order. A program that you give on the command line (`masen PROGRAM`) gets only the top level. There is no default profile.

If two sources give the same entry, the entries merge and the first source keeps it. Two mounts for the same path with different modes, or two ports with the same host port and different values, are an error that names both sources. The summary shows the source of each mount, port, allowed host and `env` name: `top level`, `profile NAME` or `command line`.

masen checks the project file when you run it, and when `--edit` or `--import` saves. The checks run in this order. The first error stops masen.

1. masen reads the YAML. It checks the `use` names, expands the variables and checks the mount modes.
2. The top level.
3. Each profile, alone. An invalid value in a profile is an error also when no entrypoint uses the profile. The error starts with the name of the profile.
4. Each entrypoint, with the top level and the profiles of its `use` list.

A profile has the same value rules as the top level. For example, `env: [HOME]`, a wrong port, an `allow` entry that is not a host name, a mount that masen refuses, and an `rw` mount of `~/.config` are errors:

```
masen: /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml: profile spare: env name "HOME" is set by masen itself and can't be listed in the project file
```

Two profiles can give the same path different modes. This is an error only of an entrypoint that uses both. The error of that entrypoint starts with its name and names both sources:

```
masen: /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml: entrypoint build: mount "x" (top level, ro) and "x" (profile git, rw) both resolve to /home/you/src/myproject/x with different modes; use one mode
```

Two entries of one profile that give the same path different modes are an error of that profile, also if no entrypoint uses it. masen checks that a host path exists only for the run or the preview that uses it.

## Required permissions

Every refusal names the path and the fix. masen refuses a project file that:

- is a symlink (replace it with a regular file),
- is not a regular file,
- has more than one hardlink (remove the extra hardlink),
- is not owned by you (`chown $USER ~/.config/masen/project-<hash>.yaml`),
- is writable by group or others (`chmod go-w ~/.config/masen/project-<hash>.yaml`),
- is larger than 1 MiB.

Mode 0644 or stricter is accepted. `~/.config/masen`, `~/.config` and `$HOME` itself (those that exist) must be owned by you and not writable by group or others (`chmod go-w ~/.config/masen`, and so on). Dirs above `$HOME` are not checked. With a umask of 002 you need a one-time `chmod`.

masen also refuses to start when `~/.config/masen/` (existing or not) overlaps the working directory or an `rw` mount, in either direction: for example `--mount ~/.config:rw`, or `~/.config` as the working directory. Otherwise the program could write the configuration for its next run, or for other projects. Mount it `ro` or `overlay` instead if you must expose it. Risk: `ro` shows every project file's allowlist and mounts to the program.

## Directories that masen refuses as the working directory

The home directory and every directory above it, `/`, `/usr`, `/etc`, `/proc`, `/dev`, `/sys`, `/run` and `/tmp` itself. Work in a working directory below your home. The check uses the physical path, with symlinks resolved. With `--workdir`, you can start masen in one of these directories if `PATH` is a different directory.
