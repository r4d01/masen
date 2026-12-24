# Mounts and devices

## Default view

| Path | What the program sees |
|---|---|
| the working directory | read-write; changes persist, `.git` included |
| `/usr`, `/etc` | read-only |
| `/bin`, `/sbin`, `/lib`, `/lib64`, `/lib32`, `/libx32` | as on the host (symlinks recreated, directories read-only) |
| sensitive files in `/etc` | hidden (empty): `/etc/environment`, `/etc/environment.d`, `/etc/machine-id`, `/etc/hostid`, `/etc/fstab`, `/etc/crypttab`, `/etc/subuid`, `/etc/subgid`, `/etc/ssh/ssh_host_*_key`, `/etc/NetworkManager/system-connections`, `/etc/wpa_supplicant` (only those that exist on the host) |
| `/tmp`, `/run` | private, in memory |
| `/dev`, `/proc` | a minimal `/dev`, the sandbox's own `/proc` |
| your home directory path | an empty, writable, in-memory directory, discarded after the run |
| `/run/masen/masen` | masen itself, read-only |

Everything else is invisible until you mount it. The program has its own user, PID, IPC, UTS, cgroup and network namespaces. Its environment is empty except `TERM`, `COLORTERM`, `LANG`, `LANGUAGE`, `LC_*`, `TZ`, `PATH`, `USER`, `LOGNAME`, `SHELL` and `NO_COLOR` (if set on the host), the variables you name under `env`, and the ones masen sets: `HOME`, `PWD` (the working directory), `MASEN=1`, and the proxy variables (`HTTP_PROXY`, `HTTPS_PROXY`, `NO_PROXY`, `NODE_USE_ENV_PROXY=1` and lowercase forms). No host sockets (SSH agent, gpg-agent, D-Bus, X11/Wayland, Docker/Podman) are reachable unless you mount them.

Risk: the working directory is writable and includes `.git`. The program can change history, hooks and config there. Use `.: ro` or `.: overlay` to prevent that.

A run only reads the project file. `masen --import` creates it and `masen --edit` changes it. A program can change the files in the working directory and in other writable mounts. Because the home directory is fresh and in memory, sessions, history and settings written there are lost after the run unless they live in an `rw` mount, and large writes there use RAM.

## Modes

Other paths are visible only when mounted, at the same absolute path, from the project file (`mounts:`) or `--mount PATH:MODE`. `~` expands to your home directory and relative paths in the project file are relative to the working directory. A relative `--mount` path is relative to the directory where you type the command, which is the working directory unless you use `--workdir`. The literal text `$HOME` is not expanded: write `~`. Modes, from least to most access:

| Mode | Effect |
|---|---|
| `hide` | an empty file or directory replaces the real one |
| `ro` | read-only (the default) |
| `overlay` | writable, but changes stay in memory and are discarded at exit |
| `rw` | read-write; changes reach the host |
| `dev` | a device node, usable; for device nodes only (see below) |

Without a mode, `--mount` uses `ro`. Without a mode, `--workdir` uses the mode in the project file, or `rw`. See [The mode of the working directory](usage.md#the-mode-of-the-working-directory).

Risk: `ro` still lets the program read everything it shows, and sends it wherever the network allows. `rw` lets it change or delete the real files.

A nested path's mode overrides its parent's, for example `.env: hide` or `secrets/: hide` inside the read-write working directory. masen protects such nested paths against being renamed away. A mode never limits what a socket allows: even `ro`, the SSH agent still signs and the Docker socket still controls the host.

### Overlay

`overlay` on a directory needs bubblewrap 0.11.0 or newer, not setuid, and Linux 5.11 or newer; masen checks this before starting and refuses otherwise. A regular file in `overlay` mode does not need that: masen gives the program a private writable copy with `--bind-data`, so the version check does not apply.

`overlay` works only on regular files and directories. masen refuses it for anything else, such as a FIFO, a socket or a device, before anything is opened:

```
masen: mount "/home/you/pipe": overlay needs a regular file or a directory, and this is a FIFO; use ro, rw or hide
```

### How programs save a mounted file

A program can write directly to a file mounted with `rw` or `overlay`. Replacing that file by rename can fail with "Device or resource busy". Mounting its directory allows replacement and exposes the other files in that directory.

| Mount | Direct write | Rename over the file | Host contents after exit |
|---|---|---|---|
| File, `rw` | works | fails | the direct write |
| File, `overlay` | works | fails | the original |
| Directory, `rw` | works | works | the replacement |
| Directory, `overlay` | works | works | the original |

Risk: a directory mount gives the program every file in that directory.

### The whole home directory

```yaml
mounts:
  "~": ro
```

This shows your real home directory read-only instead of the empty one. Risk: the program can read everything in it, including `~/.ssh`, `~/.aws`, browser profiles and shell history. Hide what must stay private (`~/.ssh: hide`), or mount only the directories it needs. Quote `"~"` in YAML.

## Missing paths

A configured path that does not exist is an error:

```
masen: mount "~/x": /home/you/x does not exist; create it, or fix the entry with masen --edit
```

If the entry is in a profile, the message starts with the name of the profile. If two sources write the same path, it names the first source:

```
masen: profile vscode: mount "~/x": /home/you/x does not exist. Check the path or update the profile with masen --edit
```

For a path with a trailing `/`, the message ends with `Create the directory or update the profile with masen --edit`.

For `--mount` the ending is `; create it, or fix or drop this --mount`. A path written with a trailing `/` ends in `; create the directory, or fix ...` instead of `create it`; files and sockets never get that text. Example:

```
masen: mount "missing files/": /home/you/project/missing files does not exist; create the directory, or fix or drop this --mount
```

## Default paths

An entry at a default path replaces the default, and the summary marks it "replaces default". The default paths are `$HOME`, the working directory, `/usr`, `/etc`, `/bin`, `/sbin`, `/lib`, `/lib64`, `/lib32`, `/libx32` and the hidden `/etc` entries. For example `.: ro` or `.: overlay` keeps the program from changing the working directory on the host; `/etc/machine-id: ro` un-hides that file (risk: a stable id that identifies your machine). The checks on the working directory stay as strict when its mode is replaced.

## Refused paths

masen refuses an entry at `/` itself, `/proc` and everything below it, `/dev` itself, `/tmp` and `/run` themselves, `/run/masen` and everything below it, and `/etc/ssh/ssh_config`, because it builds the sandbox on them. Paths below `/dev`, `/run` and `/tmp` are fine (for example `/dev/kvm`, or an agent socket under `/run/user/1000/`).

## The start directory with `--workdir`

With `--workdir`, the start directory (where you type the command) and the working directory can be different. Then `.` could mean each of the two. So masen refuses a relative `--mount` path that is the start directory or contains it. This applies to `.`, `./`, `..` and `sub/..`, in each mode, and also to a symlink that leads there. Paths such as `mydata`, `../other`, `~` and absolute paths work. Without `--workdir`, or with `--workdir .`, nothing changes. The rule is only for `--mount`: relative paths in the project file start at the working directory.

To set the mode of the working directory, use `--workdir PATH:MODE`. See [The mode of the working directory](usage.md#the-mode-of-the-working-directory). To mount the start directory, use its absolute path. From `/home/you`, with the working directory `/home/you/proj`:

```
$ masen --workdir proj --mount .:ro
masen: mount "." is the start directory /home/you or contains it, and the working directory is /home/you/proj. To set the mode of the working directory, use --workdir PATH:MODE. To mount this directory, use its absolute path /home/you
```

## Paths with `..`

masen mounts the file that you name, or it refuses the path. The system follows a symlink before it reads `..`. So `link/..` is the parent of the target of `link`, not the directory that holds `link`. masen checks each path as the system reads it. It also checks the clean path, which is the path that the sandbox gets. If the two paths lead to different files, or the clean path does not exist, masen refuses the entry. With `left/link` pointing to `../right/sub`:

```
masen: mount "../left/link/../notes" changes target after cleaning. Use the direct path
```

Write `../right/notes` instead. A path with `..` after a real directory works, for example `../right/sub/../notes`.

A component that is not a directory is also an error. A trailing slash, `/.` or `/..` after a file gives this error:

```
masen: mount "../left/notes/": /home/you/left/notes is not a directory
```

If the mount is in a profile, each error about its path, a symlink or the file type names the profile:

```
masen: profile tools: mount "~/cache/": /home/you/cache is not a directory
```

The error for an `overlay` file that masen cannot open also names the profile. It uses the path of the mount, not the quoted spelling:

```
masen: profile tools: mount /home/you/notes: open /home/you/notes: permission denied
```

A mount in the top level or in `--mount` gives the same message without the profile name.

A `.` or `..` after a directory that you cannot search is refused too, as the system refuses it. The directory needs the search permission (the `x` mode). A path that ends at the directory, also with a trailing slash, does not need this permission. A missing component before `..` gives the message of a missing path (see above). If two entries have the same clean path and the same mode, masen checks the spelling of each entry. The error names the entry that is wrong.

## Same path twice

Two entries that resolve to the same path merge when their modes are the same. This applies to the project file and `--mount` together. The first entry stays. If the modes are different, masen refuses the entries and names the source of each (`top level`, `profile NAME` or `command line`):

```
masen: mount "x" (top level, ro) and "/home/you/src/myproject/x" (command line, rw) both resolve to /home/you/src/myproject/x with different modes; use one mode
```

## Symlinks

masen refuses a mount entry whose path, or a directory on the way to it, is a symlink inside the working directory or an `rw` mount, because the program could have planted it to expose another host path on the next run. masen resolves each path itself, link by link, and checks every link on the way, including links inside a link's target and chains of links. So a path outside the working directory that leads through a link planted in the project is refused too. For example, with `~/trusted-alias` pointing to `workdir/planted`, which points to `~/private`:

```
masen: mount "/home/you/trusted-alias": /home/you/src/myproject/planted (reached through /home/you/trusted-alias) is a symlink to /home/you/private inside the writable directory /home/you/src/myproject; remove the symlink or mount the target path directly
```

A link that is part of the configured path itself is named without the "reached through" part. A link before `..` counts too, also when the clean path has no link. More than 40 links in a row are refused ("too many levels of symbolic links"). Symlinks elsewhere work: a `~/.gitconfig` pointing into a dotfiles repository mounts fine, and exposes its target.

## Devices

A device node (a character or block device such as `/dev/ttyACM0`, `/dev/kvm` or `/dev/net/tun`) is unusable in the sandbox with every mode except `dev`. `dev` works in a project file or on the command line:

```yaml
mounts:
  /dev/ttyACM0: dev     # must exist when masen starts
```

```sh
masen --mount /dev/ttyACM0:dev PROGRAM
```

Risk: the program gets the device. There is no read-only device; whatever the device allows, the program can do. A block device exposes the whole disk or partition.

- **One entry per device node.** `dev` on a directory is refused, so no single line grants every device below it: `mount "/dev/bus/usb": dev needs a device node, and this is a directory; add one entry per device, e.g. "/dev/bus/usb/NAME: dev"`. On a regular file or a socket it is refused too, with the fix "use ro, rw, overlay or hide". A symlink such as `/dev/serial/by-id/...` counts as the device it points to.
- **Other modes are refused on a device node,** with the fix naming `dev`: `mount "/dev/ttyACM0": a character device can only be mounted with dev; write "/dev/ttyACM0: dev"`. This is the same for `hide`, `ro`, `overlay` and `rw`.
- **Refused nodes.** The sandbox has its own `/dev`, and masen refuses mounts over its nodes: `/dev/null`, `/dev/zero`, `/dev/full`, `/dev/random`, `/dev/urandom`, `/dev/tty`, `/dev/console`, `/dev/core`, `/dev/stdin`, `/dev/stdout`, `/dev/stderr`, `/dev/ptmx`, and `/dev/fd`, `/dev/pts` and `/dev/shm` with everything below them. Other paths below `/dev` are allowed.
- **The device must exist when masen starts.** If it is re-enumerated afterwards (unplugged and plugged in again), the sandbox does not follow it.
- **Host permissions still decide.** The user and groups of your masen process (for example `dialout` for serial ports, `kvm`) decide whether the program may open the device. masen adds no groups and changes no permissions.
- **Devices inside a mounted directory stay unusable.** A directory mounted `ro` or `rw` that contains device nodes shows them, but they cannot be opened; mount each one with `dev`.
- **The summary** lists a `dev` entry highlighted with its type, `character device` or `block device`, and, when any is shown, one note:

  `dev: a mode does not limit a device; the program can read and write it as far as your permissions allow`

  plus, when one is a block device:

  `a block device exposes the whole disk or partition`
- The `dev` rules run at the next run, not when `masen --edit` saves.
