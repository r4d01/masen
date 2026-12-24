# Creating and editing a project file

`masen --import` creates the working directory's project file from a template. `masen --edit` replaces it with your changes. Neither needs `bwrap`, and both take no other option except `--workdir PATH`.

To work on the project file of another directory, add `--workdir PATH` in any position, for example `masen --workdir ~/src/myproject --import ./agents.yaml.tmpl`. A relative template path and a relative source directory start in the directory where you type the command. `--workdir PATH:MODE` is an error with these commands.

A project file is one file per directory, `~/.config/masen/project-<hash>.yaml`. A run only reads it; only these two commands write it.

## Importing a template

```sh
cd ~/src/myproject
masen --import ./agents.yaml.tmpl
# Other sources: use only one command. Each one creates the project file.
# masen --import https://raw.githubusercontent.com/r4d01/masen/main/templates/starter.yaml.tmpl
# masen --import ~/src/otherproject
```

The source is a file whose name ends in `.yaml.tmpl`, a local path or an `https://` URL. The source can also be a directory that has a masen project file. Import copies that project file as it copies a template: the text stays as written, the header is replaced, and the prompt and the outcomes are the same. The project file of the directory must pass the file checks of a run (owner, mode, links, size), or masen refuses it. Import creates the project file and never changes one that exists: use `--edit` for that.

**Risk.** A template can grant mounts, hosts and variables. Read it in the editor before you save it, and prefer a template you wrote or checked over a URL.

- **Only templates.** The name must end in `.yaml.tmpl`, so a saved project file is never imported by mistake. A source with `://` must be an `https://` URL: `http://` and every other scheme are refused, and so is a redirect to anything but `https://`. A download is limited to 1 MiB and 30 seconds, and masen honours `HTTPS_PROXY` and `NO_PROXY`. A local file is limited to 1 MiB too.
- **URLs in errors.** An error that names a source URL omits the user information, the query and the fragment, because they can hold a password or a token. A malformed URL shows as `<invalid URL>`. A refused redirect shows the target in the same way. A URL that has no `//` after the scheme also shows as `<invalid URL>`. If the server sends a redirect that is not a URL, masen prints `the server sent a redirect with an invalid URL`. A local path is printed as you wrote it.
- **Refused as a run is refused.** The directories and files a run refuses are refused here, with the same messages and exit code 125, before anything is read. Nothing is read and no editor starts when the project file already exists, whatever it holds.
- **The text is copied as it is.** Import expands no variable. The saved project file keeps `${masen.*}` as written, so it still works after you copy it to another directory. The first line is `# masen project file for <directory>`. If the template already starts with a line that begins with `# masen project file for `, masen replaces the text of that line: the project file has the line once. A UTF-8 byte order mark at the start, the line ending and all other bytes stay as they are. LF, CR, CRLF, U+0085, U+2028 and U+2029 end the line.

You edit the text before anything is saved. If you leave it as it was, masen asks:

```
Imported project file has not been modified. Do you want to use it anyway? [y/N]
```

`y` or `yes` (any case) goes on to the save. Anything else, including the end of input, creates nothing, prints the following and exits 0:

```
masen: no changes, /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml not saved
```

These messages end the command with exit code 125 and create nothing. The source is read once, after the project file is known not to exist and the working directory is known to lie outside the config directory:

```
masen: --import takes a local file or an https:// URL, not http://example.com/x.yaml.tmpl
masen: x.yaml is not a project file template: --import takes a .yaml.tmpl file
masen: /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml already exists; edit it with masen --edit, or remove it to import again
masen: /home/you/.config/masen/work: the working directory overlaps the config directory /home/you/.config/masen. Fix: work in a directory that doesn't contain or lie inside /home/you/.config/masen
masen: cannot read ./missing.yaml.tmpl: open ./missing.yaml.tmpl: no such file or directory; /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml not created
```

This message is for a source that does not exist and is not a `.yaml.tmpl` name, for example a directory with a wrong name. It ends the command with exit code 125 and creates nothing:

```
masen: ~/src/no-such-directory does not exist; --import needs a .yaml.tmpl template file, an https:// URL or a directory that has a project file
```

If masen cannot read the path of the source, for example because a directory above it has no search permission, it prints the cause. It ends the command with exit code 125 and creates nothing:

```
masen: stat /home/you/locked/other: permission denied
```

These messages are for a directory source. They end the command with exit code 125 and create nothing:

```
masen: /home/you/src/other has no masen project file; --import needs a directory that has one
```

A project file that fails the file checks gives the message of a run, for example when its mode lets the group write. A path that is not a directory or a template is refused with the "is not a project file template" message above.

The new first line is UTF-8. So import refuses text that starts with a UTF-16 byte order mark, in both byte orders, and a working directory path that is not UTF-8. Import refuses them before the editor starts, exits 125 and creates nothing. Convert a UTF-16 source to UTF-8 first. A UTF-8 byte order mark at the start of the source is allowed and stays as it is. These are the messages:

```
masen: --import needs UTF-8 text. Convert the UTF-16 source first
masen: --import needs a UTF-8 working directory path
```

If the working directory has a control character, U+2028 or U+2029 in its path, import exits 125 and creates nothing. masen shows the character as an escape. These characters can end a YAML comment, so a directory name could add grants to the project file:

```
masen: --import does not work in /home/you/src/a\u{2028}b: its path contains a control character or a line separator; rename the directory
```

A directory source is resolved as the operating system resolves it: each link is followed before the `..` that comes after it. If `link` points to `right/sub`, `--import ../left/link/..` imports the project of `right`, not the project of `left`.

A variable that is not known is not an import error. The text is saved as written, and the check after the save names the project file and the line (see [Variables](profiles.md#variables)).

Until the text is ready, Ctrl-C ends masen at once, because nothing exists yet that needs cleaning up. After that, signals are handled as for `--edit`.

### Your own templates

A template is a project file that uses `${masen.*}` variables where it names the directory. Save it as `NAME.yaml.tmpl` outside every working directory and import it in each directory:

```yaml
mounts:
  ${masen.WorkingDirectory}/.env: hide
```

```sh
cd ~/src/myproject
masen --import ~/templates/hide-env.yaml.tmpl
```

## Editing a project file

```sh
cd ~/src/myproject
masen --edit
VISUAL="code --wait" masen --edit
```

`--edit` works on the working directory's project file and never creates one. Without one it exits 125:

```
masen: no project file for /home/you/src/myproject; create one with masen --import SOURCE
```

An existing project file is opened even when its content is invalid, so you can fix it. The refusals of a run apply here too (same message, exit 125, no editor).

**The lock.** `--edit` locks the project file before it reads the text, and keeps the lock until it ends. A second `masen --edit` for the same directory exits 125 before its editor starts:

```
masen: /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml: the project file is locked, probably by another masen --edit. Fix: finish that session; if it is stopped, resume it with fg
```

- A session that Ctrl-Z stopped keeps the lock. Resume it with `fg`.
- The lock ends when the session ends, also after `SIGTERM` or `kill -9`. An editor that still runs after `kill -9` changes only its own copy, and masen never saves it.
- A run, `--inspect` and `--import` do not lock and do not wait for the lock.
- If the file system cannot lock the file, `--edit` refuses, because it cannot protect your text. Change the project file directly with your editor:

```
masen: /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml: cannot lock the project file: operation not supported. Fix: change the project file directly with your editor
```

**The editor.** masen uses `$VISUAL`, else `$EDITOR`, else `vi`; blank values are skipped. The value is split on white space and no shell is involved, so `VISUAL="code --wait"` works, while quotes and `$` mean nothing. An editor path that contains a space needs a wrapper script or a symlink. The path of the editing copy is added as the last argument. The editor runs on the host, outside the sandbox, with masen's terminal and environment. If it is not found:

```
masen: editor "hx" (from $EDITOR) not found: install it or set VISUAL or EDITOR
```

**The editing copy.** You never edit the project file itself. masen writes a copy (same file name, mode 0600) into a private 0700 directory under `$TMPDIR` (or `/tmp`, so one of them must be writable), and removes the directory when it exits.

**After the editor.** If the editor exits with a non-zero status or is killed by a signal, nothing is saved and the exit code is 125:

```
masen: editor exited with status 1; /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml not changed
```

If you did not change the text, nothing is written and the exit code is 0 (the `no changes` line shown above).

**Checks on save.** The text is saved as you typed it, valid or not. Right after the save masen runs the checks the next run starts with. It checks the top level, each profile alone and each entrypoint, in this order (see [Profiles](profiles.md#what-a-run-gets)). The checks are: the project file format, `~user` paths, mount paths masen refuses, a repeated YAML key, two mount entries for the same path with different modes (once `~` and relative paths are expanded; entries with the same mode merge), `env` names masen sets itself, and the overlap of the working directory or an `rw` mount with the config directory. The checks that depend on the host (missing paths, symlinks, sockets, devices, executables) are left to the run.

If the text fails a check, masen prints the first error, ending in `; saved`, and exits 125. The project file holds your text, and the next run prints the same error without `; saved`:

```
masen: /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml: mounts: "~/x": unknown mount mode "bogus" (use hide, ro, overlay, rw or dev); saved
```

For a YAML error, masen shows only the first issue. For example, if line 1 has the unknown field `bogus`, the message is:

```
masen: /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml: line 1: unknown project file field "bogus"; saved
```

The 1 MiB limit also applies to the project file text with its header. A text over the limit is not saved: masen skips the confirmation prompt, prints the size error and the path of the editing copy, which stays, and exits 125. Shorten the draft before you try again:

```
masen: /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml: the project file is larger than 1048576 bytes. Fix: shorten the project file to 1 MiB or less; not saved, your text is in /tmp/masen-edit-1234567890/project-0123456789abcdef0123456789abcdef.yaml
```

**Saving.** A text that passes the checks is saved with one line and exit code 0, and no warning or summary:

```
saved /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml
```

The project file is replaced and keeps its permissions. If the project file changed on the host while you were editing, masen does not overwrite it. It keeps your text and exits 125:

```
masen: /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml changed while you were editing; your text is in /tmp/masen-edit-1234567890/project-0123456789abcdef0123456789abcdef.yaml
```

Merge by hand, then remove that directory.

If the save fails before the new project file is in place, masen keeps your draft in a private directory and prints its path. Copy the draft somewhere permanent before you try again, and remove the directory when you have your changes:

```
masen: disk full; not saved, your text is in /tmp/masen-edit-1234567890/project-0123456789abcdef0123456789abcdef.yaml
```

If the editor leaves the draft unreadable, for example with mode 000, masen cannot read your text. It keeps the draft and prints the cause and the path. Give back the read permission, copy the draft and remove the directory:

```
masen: cannot read the editing copy: open /tmp/masen-edit-1234567890/project-0123456789abcdef0123456789abcdef.yaml: permission denied; not saved, your text is in /tmp/masen-edit-1234567890/project-0123456789abcdef0123456789abcdef.yaml
```

The editing directory stays in these cases and after `kill -9`: a conflict, a text over 1 MiB, a failed save and a draft that masen cannot read.

**Conflict window.** masen compares the project file with what you opened just before it writes the new text to a temporary file, syncs it and puts it in place. Another `masen --edit` cannot change the file in this time, because of the lock. A program that does not know the lock can. Its change between that comparison and the moment the new file is in place is overwritten without a conflict.

If the project file is in place but masen could not open or sync its directory, the project file may be lost in a crash. masen prints the directory and the error, and exits 125. The new text is in the project file, so there is no separate copy. If the text also fails a check, the usual `; saved` line follows it:

```
masen: /home/you/.config/masen: input/output error; /home/you/.config/masen/project-0123456789abcdef0123456789abcdef.yaml saved, but may not survive a crash
```

**Signals.** While the editor runs, Ctrl-C and Ctrl-\ belong to the editor. `SIGTERM` and `SIGHUP` are passed to the editor, and masen then aborts with `masen: received SIGTERM; <path> not changed`, exit 125. A save in progress is never interrupted.

## Exit codes

Both commands return one of these exit codes. See also [exit-codes.md](exit-codes.md).

| Outcome | Exit | Where is the text? |
|---|---:|---|
| Saved and the checks passed | 0 | In the project file |
| Edit with no changes | 0 | In the original project file, also when it is not valid |
| Unchanged import declined, or end of input at the prompt | 0 | No project file is created |
| Saved and a check failed | 125 | In the project file. Run `masen --edit` to fix it |
| The config directory could not be synced | 125 | In the project file. A crash can lose it |
| Conflict, text over 1 MiB, a draft masen cannot read, or a write failed before the project file was in place | 125 | In the draft at the printed path. The existing project file is not changed |
| The editor failed, or masen refused to start (also when another `--edit` holds the lock) | 125 | No project file change. No copy is kept |

## Inside the sandbox

The config directory is not in the sandbox unless you mount it, and then only `ro` or `overlay`. So `masen --edit` run inside the sandbox can't change your project files: a save to a `ro` directory fails, and with `overlay` or no mount the project file stays in memory and is gone after the run. An import there fetches through masen's proxy and allowlist.

A program in the sandbox can lock a project file that you mount `ro`, and so block `masen --edit` on the host while the program runs. With `overlay` this is not possible, because the program locks only its own copy.
