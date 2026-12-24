# masen

masen runs untrusted programs, for example scripts and build tools, in a [bubblewrap](https://github.com/containers/bubblewrap) sandbox on Linux. The network proxy allows no hosts by default.

Do not mount sensitive data that the program must not read. Do not mount directories with links to such data. You decide what to mount: masen does not refuse a mount because of its content.

**The working directory is writable by default, including `.git`.** Back up your work first. Review changes before you run anything on the host. Programs can send data from read-only mounts to any host you allow. See the [threat model](manual/threat-model.md).

## First run

[Install masen](manual/install.md) with Go 1.27.5 or newer. Linux must allow unprivileged user namespaces. Keep a non-setuid `bwrap` on your `PATH`.

Try a new directory. No project file is necessary.

```sh
cd "$(mktemp -d "$HOME/masen-demo.XXXXXX")"
masen --inspect --mount .:ro
```

`--inspect` shows the access and does not start a program. Look for `Working directory ro` (read-only). The next command prints the summary and runs the program at once.

```sh
masen --mount .:ro ls -a
```

Put masen options before the program. `--mount` applies to one run.

## Save a command

The [minimal template](templates/minimal.yaml.tmpl) defines one named command (an entrypoint).

```yaml
# This is a minimal masen project file. It has one entrypoint, no extra mounts, no network and no credentials.
entrypoints:
  - name: hello
    command: [echo, hello]
    description: Print a greeting
```

Stay in the demo directory. Import the template from the checkout in the installation guide.

```sh
masen --import ~/opt/masen-src/templates/minimal.yaml.tmpl
```

masen opens `$VISUAL`, else `$EDITOR`, else `vi`. Close the editor without changes. In `vi`, type `:q` and press Enter. masen asks about the unchanged file. Answer `y` to create the project file of this directory.

```sh
masen --inspect --entrypoint hello
masen --entrypoint hello
```

The preview now shows `Working directory rw` (writable). The command prints `hello`. Use `masen --edit` to change the project file.

## What works today

- [Run a program](manual/usage.md): the command line and the summary before each run.
- [Working directory](manual/usage.md#the-working-directory): `--workdir` selects a different directory and can set its mode.
- [Terminal sessions](manual/exit-codes.md): Ctrl-Z, `fg`, signals and exit codes.
- [Entrypoints](manual/entrypoints.md): named commands, run by name or from a menu.
- [Mounts](manual/mounts.md): `hide`, `ro`, `overlay`, `rw` and `dev`.
- [Profiles](manual/profiles.md): named sets of mounts, env names, hosts and ports.
- [Import and edit](manual/import-edit.md): one project file for each directory, with `${masen.*}` variables.
- [Inspect](manual/usage.md#inspect): shows what a run gets, but does not start it.
- [Network](manual/network.md): a proxy to allowed hosts, and a list of refused requests.
- [Ports](manual/ports.md): `--port` or `ports:` expose a port of the program.
- [Recipes](manual/recipes.md): git, the GitHub CLI, Claude Code and VS Code.

The name comes from Bill Masen in *The Day of the Triffids*. [MIT license](LICENSE).
