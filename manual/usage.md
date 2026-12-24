# Command line and summary

```
masen [--workdir PATH[:MODE]] [--mount PATH[:MODE]]... [--port ENTRY]... PROGRAM [ARGS...]
masen [--workdir PATH[:MODE]] [--mount PATH[:MODE]]... [--port ENTRY]... [--entrypoint NAME]
masen --inspect [--workdir PATH[:MODE]] [--mount PATH[:MODE]]... [--port ENTRY]... [--entrypoint NAME]
masen --edit [--workdir PATH]
masen --import FILE.yaml.tmpl|https://URL.yaml.tmpl|DIRECTORY [--workdir PATH]
```

| Option | Meaning |
|---|---|
| `--workdir PATH[:MODE]` | Use the directory `PATH` as the working directory, not the current directory. `MODE` is `ro`, `overlay` or `rw`. See "The working directory" below. |
| `--mount PATH[:MODE]` | Add a mount for this run only; repeatable. `MODE` is `hide`, `ro` (the default), `overlay`, `rw` or `dev`. The value is split at its last colon, so `/data/a:b:ro` mounts `/data/a:b` read-only. See [mounts.md](mounts.md). |
| `--port ENTRY` | Expose a TCP port that the program listens on in the sandbox, for this run only; repeatable. See [ports.md](ports.md). |
| `--entrypoint NAME` | Run the entrypoint `NAME` of the project file. See [entrypoints.md](entrypoints.md). |
| `--inspect` | Show what a run gets, without a run. Takes no program. See "Inspect" below. |
| `--edit` | Edit the working directory's project file. Takes no other option except `--workdir PATH`. See [import-edit.md](import-edit.md). |
| `--import SOURCE` | Create the working directory's project file. `SOURCE` is a template file, an HTTPS URL or a directory with a project file. Takes no other option except `--workdir PATH`. See [import-edit.md](import-edit.md). |
| `-h`, `--help` | Show the examples and all options on stdout, exit 0. |

Parsing stops at the first argument that is not an option, so everything after `PROGRAM` goes to it unchanged: `masen ls --import x` runs `ls`. Only mounts, ports and the mode of the working directory have a command-line form. The allowlist and environment variables are set only in the project file, so network and environment access is always written down.

## Usage errors

A usage error prints one line with a correction on stderr and exits 125. It does not print the help text. `masen --help` shows the full help.

| Mistake | Message |
|---|---|
| unknown option | `masen: unknown option --bogus. Try masen --help` |
| no program and no project file | `masen: no program or project file here. Try masen --mount .:ro ls, masen --import SOURCE, or masen --help` |
| project file without entrypoints | `masen: no program and no entrypoint in the project file. Try masen --edit to add entrypoints, or masen --help` |
| `--mount` without a path | `masen: --mount needs a path. Try masen --mount .:ro ls` |
| `--port` without a mapping | `masen: --port needs a mapping such as --port 8080:3000. Try masen --help` |
| `--workdir` without a directory | `masen: --workdir needs a directory. Try masen --help` |
| `--workdir` more than once | `masen: --workdir can be given only once. Try masen --help` |
| `--edit` or `--import` with other options | `masen: --edit takes no other option except --workdir. Try masen --help` |
| `--edit` or `--import` with `--workdir PATH:MODE` | `masen: --edit takes no mode for --workdir. Try masen --help` |

A `--workdir` directory that does not exist or is not a directory gives an error with exit code 125. masen does not create the directory:

```
masen: --workdir nope: lstat /home/you/nope: no such file or directory
masen: --workdir notes.txt is not a directory
```

Other messages for wrong usage are in [exit-codes.md](exit-codes.md).

Output of masen itself (warning, summary, refusals, errors) goes to stderr, so the program's stdout stays clean. It is coloured on a terminal and respects `NO_COLOR`. Strings that come from the sandbox or the project file are printed escaped.

## The working directory

The start directory is the directory where you type the command. By default, it is also the working directory: the program starts there, and masen uses the project file of this directory.

`--workdir PATH` makes `PATH` the working directory. The program starts in `PATH`, and masen uses the project file of `PATH`. In the project file, `.` and relative paths mean `PATH`, and `${masen.WorkingDirectory}` is the physical path of `PATH`. The checks of masen apply to `PATH`, as to a current directory. The program does not see the start directory unless you mount it.

```
cd ~
masen --workdir /tmp/playground --mount mydata:ro ls
```

In this example, the program starts in `/tmp/playground` and reads `~/mydata`. It cannot change `~/mydata`, and it cannot see other files of the home directory.

- A relative `--workdir` path and a relative `--mount` path start at the start directory.
- masen resolves the `--workdir` path as the system does: it resolves a link before the `..` that follows it. The checks use the physical path, also for a link or `link/..`.
- masen does not expand `~` in the `--workdir` path. The shell expands it in `--workdir ~/x`. bash does not expand it in `--workdir=~/x`.
- masen does not change its own directory, and it does not create `PATH`.
- If a message tells you to run `masen --edit` or `masen --import`, add the same `--workdir PATH` to that command.

### The mode of the working directory

`--workdir PATH:MODE` sets the mode of the working directory for this command. `MODE` is `ro`, `overlay` or `rw`. The last summary line shows the mode.

```
masen --workdir /tmp/playground:ro ls
```

- Without `:MODE`, masen adds nothing. The `.` entry of the project file applies, or the default `rw`. This is different from `--mount`, where no mode means `ro`.
- `--workdir PATH:MODE` is the same as `--mount PATH:MODE` for the physical path of `PATH`. The rules of mounts apply, with `command line` as the source.
- The same mode as in the project file, a profile or `--mount` merges. A different mode is an error that names both sources. A command never changes `ro` to `rw` silently. To change the mode, edit the project file.
- masen refuses `hide`, `dev`, an unknown mode and an empty mode:

```
masen: --workdir "/data/a:b": "b" is not a working directory mode (use ro, overlay or rw); a path containing a colon needs an explicit mode, for example PATH:rw
```

- masen splits the value at the last colon. A `PATH` that contains a colon needs an explicit mode, for example `--workdir /data/a:b:rw`.
- `overlay` needs the same bubblewrap version as an `overlay` mount.

## The summary

Every run prints the warning and a summary of what the program can reach. It does not pause for approval. This one is shortened:

```
Do not mount sensitive data that the program must not read. Do not mount directories with links to such data.

Project file: /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml
Entrypoint: build
Mounts:
  /home/you/.gitconfig  ro  top level
  /home/you/notes  ro  command line
  /home/you/src/myproject/.env  hide  top level
  /home/you/.cache/go-build  overlay  top level
  /home/you  empty writable in-memory home, discarded after the run
  /home/you/src/myproject  rw  working directory
  system directories (ro): /bin -> usr/bin, /etc, /lib -> usr/lib, /sbin -> usr/sbin, /usr
  hidden in /etc (10): /etc/environment, /etc/fstab, /etc/machine-id, ...
  /etc/ssh/ssh_config  generated by masen
  /run/masen/masen  masen itself (ro)
  fixed private: /tmp /run /dev /proc
Ports:
  127.0.0.1:3000 -> sandbox 3000  command line
Network:
  proxy.golang.org  top level
  github.com  top level
  github.com:22  profile git
  [::1]:8080  top level
Environment (names only):
  HOME, HTTPS_PROXY, ..., GOFLAGS (top level), GITHUB_TOKEN (profile git, unset)
```

- Each mount, port and allowed host ends with its source, and each `env` name has its source in brackets: `top level`, `profile NAME` or `command line`.
- `Project file:` is the project file's path. Without a project file it reads `Project file: none for this directory, using the defaults; masen --import SOURCE creates <path>`.
- `Entrypoint: NAME` appears when the program is an entrypoint (named, the only one or chosen from the menu). It shows the name only, never the arguments. A program given on the command line has no such line.
- `rw` mounts and sockets are highlighted. So are host addresses that are not loopback for exposed ports (marked `open to the network`), and environment names that look secret (`*TOKEN*`, `*SECRET*`, `*PASSWORD*`, `*KEY*`, `*CREDENTIAL*`).

Read the summary every time.

## The last line

The summary ends with one line. It starts with the mode of the working directory mount, so that a long path cannot push the mode out of view. Then it shows the physical working directory and the project file status. If an entrypoint is selected, it shows the entrypoint name last. The line works with `NO_COLOR`.

```
Working directory ro  /home/you/src/myproject  project file loaded  entrypoint build
Working directory rw  /home/you/src/myproject/sub  no project file, defaults apply
```

A project file applies only to the directory where you created it. In a subdirectory, masen uses the project file of that directory, or the defaults.

## Inspect

`masen --inspect` shows what a run of `masen PROGRAM` gets in this directory: the top level only. It loads and checks the project file, resolves the mounts and prints the full summary with the last line. If the project file has entrypoints, the output starts with a label and ends with a list of the entrypoints with their profiles:

```
Preview for masen PROGRAM (top level only).
...
Entrypoints:
  build  top level only
  review  uses git, claude
To preview an entrypoint, run masen --inspect --entrypoint NAME
No ports opened. No program started.
```

The line `...` stands for the summary. If there is only one entrypoint, the line `To preview an entrypoint` has its name in place of `NAME`. Without entrypoints, there is no label and no such line.

If the command has `--workdir`, `--mount` or `--port`, the line is different, so that the options stay in the next preview:

```
To preview an entrypoint with the same options, add --entrypoint NAME to your command
```

Add `--entrypoint NAME` to the same command. With one entrypoint, the line has its name in place of `NAME`.

`masen --inspect --entrypoint NAME` prints the same summary as a run of that entrypoint, with the line `Entrypoint: NAME`. It does not list the entrypoints. It ends with the line `No ports opened. No program started.`

It shows no entrypoint arguments and no environment values. The ports in the `Ports:` section are planned: masen did not test if the host ports are free. `--inspect` shows no menu, opens no port and starts no program. Use `masen true` to test that the sandbox starts.

`--mount` and `--port` show what a run with the same options gets. Without a project file, `--inspect` shows the defaults. An error exits with 125, as in a run.

| Situation | Message |
|---|---|
| `--inspect` and a program | `masen: --inspect takes no program` |
