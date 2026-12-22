# masen

Run untrusted software (scripts, build tools, AI agents, ...) on Linux in a sandbox that sees only the working directory, read-only system directories, the paths you mount, and the network hosts you allow. A single Go binary built on [bubblewrap](https://github.com/containers/bubblewrap). Every run shows exactly what the program can reach.

## Warning

> **DO NOT MOUNT SENSITIVE DATA YOU DON'T WANT TO SHARE WITH THE AGENT. DO NOT MOUNT DIRECTORIES WITH LINKS TO SENSITIVE DATA.**

masen prints this before every run. What to mount is your decision and your responsibility: masen does not refuse a mount because of what it contains. Anything you mount or pass in (`~/.ssh`, an agent's credentials, a token in `env`, the Docker socket) is readable inside the sandbox, and a program that can read it can send it to every host you allow.

The working directory is read-write, `.git` included. The program can read, change or delete all of it, and can change history, hooks and config that later run on your host. Commit or back up first, and review the changes before you run anything from the working directory on the host. See the [threat model](manual/threat-model.md).

## What works today

- Run any program in the sandbox. masen forwards signals and returns the program's exit code. Ctrl-Z and `fg` work. For interactive prompts, keep stdin connected to a terminal.
- Entrypoints: named commands in the project file, run by name, directly or from a menu.
- Mounts (`hide`, `ro`, `overlay`, `rw`, `dev`) from the project file or `--mount`.
- Profiles: named sets of mounts, env names, allowed hosts and ports. Each entrypoint gets only the top level and the profiles in its `use` list.
- One project file per directory, created with `--import` (from a template, a URL or a different directory) and changed with `--edit`. A project file keeps its `${masen.*}` variables.
- `--inspect` shows what a run gets, but does not start a run. `--inspect --entrypoint NAME` shows what an entrypoint gets.
- Network only through a proxy to allowed hosts, with refused requests listed after the run.
- Exposed ports with `--port` or `ports:`.
- A warning and a summary of everything the sandbox can reach, before every run.
- A quick start here and a user manual in `manual/`, one page per topic.

## Install

You need Linux with unprivileged user namespaces, [bubblewrap](https://github.com/containers/bubblewrap) (`bwrap`) on `PATH`, and Go 1.27.5 or newer to build (older 1.27 releases have standard-library vulnerabilities). On Debian 13: `apt install bubblewrap`, and install Go from go.dev.

```sh
git clone https://github.com/r4d01/masen.git ~/opt/masen-src      # not inside a project you sandbox
cd ~/opt/masen-src
CGO_ENABLED=0 go build -trimpath -o masen ./cmd/masen
mkdir -p ~/.local/bin
install -m 0755 masen ~/.local/bin/masen
```

Check that `~/.local/bin` is on your `PATH`:

```sh
command -v masen
```

If that prints nothing, add `export PATH="$HOME/.local/bin:$PATH"` to your shell's startup file and open a new shell. Keep the `masen` and `bwrap` executables outside the working directory and all writable mounts: masen refuses to run when one of them lies inside. More in [install.md](manual/install.md).

## First run

Go to a working directory below your home (not your home directory itself) and run a program that does nothing:

```sh
cd ~/src/myproject
masen true
```

masen prints the warning and a summary, then runs the program. The summary does not pause for approval, so read it. Look at:

- `Project file:` says there is no project file, so the defaults apply.
- `Mounts:` lists the working directory as `rw`, system directories as read-only, and an empty in-memory home.
- `Network:` says `no hosts allowed`: the program has no network until you allow hosts in a project file.
- `Environment (names only):` lists the variables the program gets.

The summary is explained in [usage.md](manual/usage.md). Now try a run where the working directory is read-only, so the program cannot change your files or `.git`:

```sh
masen --mount .:ro ls
```

Options go before the program. Everything after the program is passed to it unchanged.

## A project file and an entrypoint

A project file holds the mounts, network hosts, environment variable names, ports and named commands (entrypoints) for one directory. This one has one command and gives the program no extra access. The working directory, with `.git`, is still writable by default:

```yaml
# This is a minimal masen project file. It has one entrypoint, no extra mounts, no network and no credentials.
entrypoints:
  - name: hello
    command: [echo, hello]
    description: Print a greeting
```

It is in the repository as `templates/minimal.yaml.tmpl`. Create the project file for the working directory from it:

```sh
masen --import ~/opt/masen-src/templates/minimal.yaml.tmpl
```

masen opens the template in your editor (`$VISUAL`, else `$EDITOR`, else `vi`) and saves it as the project file when you close it. If you leave the text unchanged, it asks:

```
Imported project file has not been modified. Do you want to use it anyway? [y/N]
```

Answer `y` to keep it. The source can also be an `https://` URL, or a different directory that has a masen project file: masen then copies the project file of that directory. Then run it:

```sh
masen --inspect --entrypoint hello   # show what hello gets, without a run
masen                       # runs the only entrypoint; with several, shows a menu
masen --entrypoint hello    # runs it by name
masen --edit                # change this directory's project file
masen --inspect             # show what masen PROGRAM gets, and list all entrypoints
```

`--edit` saves your text as you typed it, also when the project file has errors. A message that ends in `; saved` means your text is in the project file: run `masen --edit` again to fix it. See the [editing outcomes](manual/import-edit.md#exit-codes) for other cases. Project files are kept in `~/.config/masen/`, one per directory, outside the sandbox: the program cannot reach them unless you mount that directory.

To give the program more, add lines to the project file, each with a risk:

```yaml
mounts:
  ~/notes: ro       # risk: the program can read your notes and send them to any allowed host
allow:
  - github.com      # risk: the program can send any data it can read to github.com
```

For Claude Code, VS Code, git and the GitHub CLI, see [recipes.md](manual/recipes.md).

## Manual

- [usage.md](manual/usage.md): command line options and the summary.
- [install.md](manual/install.md): requirements, building, development.
- [profiles.md](manual/profiles.md): where project files live and what they hold.
- [mounts.md](manual/mounts.md): the default view, mount modes and devices.
- [ports.md](manual/ports.md): expose a port of the program to the host.
- [network.md](manual/network.md): the allowlist, refused requests and ssh.
- [entrypoints.md](manual/entrypoints.md): named commands and the menu.
- [import-edit.md](manual/import-edit.md): `--import`, `--edit` and writing templates.
- [exit-codes.md](manual/exit-codes.md): exit codes, error messages, terminal sessions and signals.
- [threat-model.md](manual/threat-model.md): what masen does and does not protect.
- [recipes.md](manual/recipes.md): git, the GitHub CLI, Claude Code, VS Code and the starter template.

## License

See [LICENSE](LICENSE).

## Why masen

> ‘Of the fact that they know what is the surest way to put a man out of action – in other words, they know what they’re doing. Look at it this way. Granted that they do have intelligence; then that would leave us with only one important superiority – sight. We can see, and they can’t. Take away our vision, and the superiority is gone. Worse than that – our position becomes inferior to theirs because they are adapted to a sightless existence, and we are not.’
> – Walter Lucknor, *The Day of the Triffids*

*masen keeps the triffids staked and your eyes open: every run shows exactly what the agent can reach.*

In John Wyndham’s *The Day of the Triffids*, Bill Masen works with triffids: useful but dangerous plants, kept staked so they can do no harm. `masen` does the same with untrusted software: you decide which tools, directories, files and network hosts a program can reach, and masen keeps it from harming the host. His colleague Walter Lucknor warned that people stay safe only while they can still see, so masen also shows on every run exactly what the program can reach. Sight stands for your oversight: the summary is printed on every run, and the configuration stays out of the program's reach.
