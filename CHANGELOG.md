# Changelog

## Unreleased

- Breaking: masen now checks each profile, also a profile that no entrypoint
  uses. Before, a project file with an invalid value in an unused profile
  passed. Now that value stops every run in the directory, also
  `masen PROGRAM`, until you correct it with `masen --edit`. Examples are
  `env: [HOME]`, a wrong port or host, a mount that masen refuses, and an
  `rw` mount of `~/.config`.
- Breaking: if stdin is a pipe, a file or `/dev/null`, the program no longer
  gets a controlling terminal. A prompt through `/dev/tty` now fails at once.
  Before, it waited for input that never came, and the terminal could show a
  secret that you typed. In such a run, a program also cannot write to
  `/dev/tty` or use job control. To keep prompts, put the data in a file and
  use `masen sh -c 'PROGRAM < data.txt'`.
- Breaking: masen now mounts the file that you name, or it refuses the path.
  Before, a path such as `../left/link/../notes` could give the program a
  different file, because masen removed `link/..` before it followed the link.
  masen now refuses such a path if its target changes. It also refuses a
  missing directory before `..`, a slash after a file, and a link in a
  writable directory before `..`. Use the direct path.
  masen also refuses `.` or `..` after a directory that you cannot search.
- Breaking: masen now refuses a null item in `env`, `allow` and `ports`, for
  example `NULL`, `~` or a bare `-`. Before, it ignored the item without a
  message. The error gives the line. Remove the item, or quote a literal name
  such as `"NULL"`.
- Breaking: masen now refuses `PWD` in `env`, because it always sets `PWD` to
  the working directory. Before, the entry had no effect, and the summary could
  show `PWD` as unset. Remove the name with `masen --edit`. The summary now
  always shows `PWD`.
- Breaking: `masen --edit` now refuses to start if it cannot lock the project
  file, because it cannot protect your text. This can be the case on NFS. Change
  the project file directly with your editor. The next run checks it as before.
- The new option `--workdir PATH` selects a different working directory, so `cd`
  is not necessary. The program starts in `PATH`, and masen uses the project
  file of `PATH`. A relative `--mount` path starts at the directory where you
  type the command. An example from the home directory is
  `masen --workdir /tmp/playground --mount mydata:ro ls`. masen does not create
  `PATH`.
- `--workdir PATH:MODE` sets the mode of the working directory for one command:
  `ro`, `overlay` or `rw`. Without a mode, the project file or the default `rw`
  applies. masen refuses a mode that is different from the mode in the project
  file.
- `--workdir PATH` also works with `--edit` and `--import`, but without a mode.
  The error for other options now says `takes no other option except --workdir`.
- With a different `--workdir`, masen refuses a relative `--mount` path that is
  the directory where you type the command, or that contains it. Examples are
  `.` and `..`. Such a path could mean each of the two directories. The error
  tells you what to use for each of them.
- The errors for a refused working directory now say `work in a directory` in
  place of `run masen from a directory`, because `--workdir` can also select it.
- `masen --edit` now refuses to start if another `masen --edit` has the project
  file of the directory open. Before, two sessions that saved at the same moment
  could both report success, and one text was lost.
- Ctrl-Z now stops a run and returns control to the shell, and `fg` resumes
  it. Before, the terminal did not react, also not to Ctrl-C. After `bg`, the
  run stops again, because masen needs the terminal.
  If the terminal on stdin is not the controlling terminal of masen, no shell
  can resume the run. The program then continues at once and keeps its input.
- Ctrl-Z now also stops the program if stdin is a pipe, a file or `/dev/null`.
  Before, only masen stopped. The program continued and could change files after
  the shell showed the prompt. `fg` resumes the run. After `bg`, such a run
  continues in the background. As without masen, a process in a different
  process group can continue.
- If stdin is not a terminal, `SIGCONT` to masen now resumes a program that
  stopped itself. Before, the program stayed stopped.
- If stdin is a read-only terminal and you redirect stdout and stderr, for
  example `masen PROGRAM </dev/tty >run.log 2>&1`, prompts to `/dev/tty` now
  show. Before, they were lost, and a large write blocked the program.
- If stdout and stderr are different terminals, each terminal now gets only its
  own output. Before, all output went to the stdout terminal. If stdin is a
  different terminal, text for `/dev/tty` now goes to the stdin terminal.
- masen now ends within about 2 seconds after the program if the terminal output
  is paused. It drops the output and the refused requests that the terminal does
  not accept in this time, and it keeps the exit code. Before, masen waited until
  the output continued, and the terminal could stay in raw mode.
- A slow terminal now has 1.5 seconds for the last output of a program. Before,
  it could lose output after 0.1 seconds.
- If a terminal closes during a run, the program now loses it too, as without
  masen. Before, a program that waited for input or output could continue to run
  without a terminal.
- The error for an `overlay` file that masen cannot open now names the profile
  of the mount.
- The error for a program that cannot start now stays on one line, also if the
  program name contains a newline.
- `--import` now keeps the full text of a file whose first line ends with a
  carriage return only. Before, it could save only the first line and report
  success, so the working directory could become writable. A file that starts
  with a UTF-8 byte order mark now also imports correctly.
- `--import` of a directory now follows a link before the `..` that comes
  after it. Before, it could copy the project file of a different directory.
- `--import` now refuses a working directory with U+2028 or U+2029 in its
  path. Before, the name of such a directory could add grants to the project
  file.
- Input that you type or paste after Enter in the entrypoint menu now goes to
  the program. Before, a part of it could be lost.
- The exit code is now 126, not 127, if masen finds the program but cannot
  start it, for example a script with a missing interpreter.
- The manual now explains the difference between 126 and 127 for a file
  without execute permission. A search on `PATH` skips the file (127), but an
  explicit path to the file gives 126.
- masen can now finish as a background job if stdin is not a terminal, for
  example `masen true </dev/null &`. Before, it stopped at the end of the run.
  Such a run also no longer discards text that you typed for the next command.
- If stdin is not a terminal, a run now ends without an extra wait of about
  0.1 seconds. Its output on the terminal no longer has an extra carriage
  return on each line.
- The entrypoint menu now also works on a terminal that reports zero rows.
  Before, masen stopped with the message that the menu does not fit.
- The error for a missing mount in a profile now starts with the name of the
  profile. It tells you to check the path or to update the profile.
- Errors about the path, a symlink or the file type of a mount in a profile now
  also name the profile. An example is `profile tools: mount "~/cache/":
  /home/you/cache is not a directory`.
- The errors of `--import` no longer show the user information, the query and
  the fragment of a URL. Before, an error could show a password or a token.
  This also applies to the address of a refused redirect.
- In the starter template and the Claude Code recipe, the path of the session
  directory now ends in `/`. If the directory is missing, the error tells you
  to create it.
- An executable file that you mount alone with `overlay` now stays executable.
  Before, a start of that file failed with exit code 126.
- `--import` now refuses text with a UTF-16 byte order mark and a working
  directory path that is not UTF-8. Before, it could save a project file with
  mixed encodings, which no run could read. Convert a UTF-16 source to UTF-8
  first.
- The manual, the starter template and the Claude Code recipe now tell that a
  program cannot always replace a file that is mounted alone, also with `rw`.
  So a token refresh can fail.
- The error for an invalid value in a profile now starts with the name of the
  profile, for example `profile spare: env name "HOME" is set by masen itself`.
  Two profiles can still give the same path different modes, if no entrypoint
  uses both.
- If the editor leaves the draft of `--edit` or `--import` unreadable, your
  text is no longer lost. masen keeps the draft and prints the cause and the
  path of the draft.
- The warning before each run is now in normal letters and applies to each
  program. Before, it was in capital letters and named an agent. Its meaning did
  not change.
- If the project file has entrypoints, `masen --inspect` now starts with
  `Preview for masen PROGRAM (top level only).` After the list of the
  entrypoints, it shows the command that previews an entrypoint. If you gave
  `--workdir`, `--mount` or `--port`, it tells you to add `--entrypoint` to the
  same command, so that the preview keeps these options.
- An error that lists only the first ten entrypoint names now tells you to
  use `masen --inspect` or `masen --edit` to see all names.
- If masen cannot read the path of an `--import` source, the error now gives
  the cause, for example `permission denied`. Before, it could say that the
  source is not a template.
- Messages now say `masen --import SOURCE`. `SOURCE` is a template file, an
  HTTPS URL or a directory with a project file.
- An error in a project file no longer shows `line 0`. If masen does not know
  the line, for example after a YAML merge, the error has no line number.
- The starter template no longer has the GitHub CLI profile and entrypoint.
  The GitHub CLI recipe stays in `manual/recipes.md`.
- Manual fixes: the pages now say that two mounts with the same path and the
  same mode merge, and that `masen true` checks only the top level. They also
  give the full order of the project file checks. The README says to keep the
  `masen` and `bwrap` executables outside the working directory and all
  writable mounts.
- Profiles: a project file can hold a `profiles` list. Each profile has a
  name, and its own mounts, env names, allowed hosts and ports. An entrypoint
  gets the top-level grants and the profiles in its `use` list.
  `masen PROGRAM` gets only the top-level grants.
- If two sources give the same mount destination different modes, or the
  same host port different values, masen stops. The error names both
  sources. A `--mount` or `--port` that is identical to an entry in the
  project file is now permitted.
- The summary shows the source of each mount, port, allowed host and env
  name: `top level`, `profile NAME` or `command line`.
- `masen --inspect` shows the top-level summary and the `use` list of each
  entrypoint. `masen --inspect --entrypoint NAME` shows the summary that a
  run of NAME shows.
- A save with `--edit` or `--import` checks the top level, each profile and
  each entrypoint, so an invalid value or a conflict shows before a run.
- The starter template has one profile for each tool. The `vscode`
  entrypoint cannot read the Claude Code credentials.
- New terms: the "working directory" is the directory where masen runs, and
  the "project file" holds its configuration. masen uses "directory", not
  "folder", in all messages and pages.
- If the entrypoint menu cannot show a full name, masen does not show the menu.
  It lists up to ten names. If only the footer does not fit, the menu uses a shorter footer.
- `masen --help` starts with two examples for a directory without a project file. A
  usage error now prints one short line with a correction, not the full help.
- If the path for `--import` does not exist, the message names all the
  sources that `--import` accepts: a template file, a URL or a directory.
- `--inspect` shows each port one time, in the "Ports:" section of the summary.
- Manual fixes: the ports example no longer uses the same host port two
  times, `--edit` and `--import` have one table of outcomes, and the recipes
  use `${masen.*}` variables in place of fixed paths.
- The comments in the starter and minimal templates now use simpler English.
  The templates grant the same access as before.
- Project files keep their `${masen.*}` variables. masen expands them each time it
  loads the project file, only in mount paths and entrypoint commands. A project
  file copied to a different directory gets the paths of that directory. A
  directory path
  with `#`, `:` or a quote is now permitted.
- `--import` copies the source text and does not expand it. It replaces an
  existing `# masen project file for` first line and does not add a second one.
- `masen --import DIRECTORY` copies the project file of a different
  directory. If that directory has no project file, masen refuses it.
- `masen --inspect` shows the summary, all entrypoint names and the planned
  ports. It does not show a menu, open a port or start a program. It accepts
  `--mount` and `--port`.
- The summary now ends with one line: the mode of the working directory, its
  path, the project file status and the selected entrypoint.
- If `--edit` or `--import` cannot write the project file, your text is no longer
  lost: masen keeps the draft and prints its path.
- In the entrypoint menu, a signal that the launcher ignored no longer makes
  masen hang; it exits with 128 plus the signal number.
- Save and run now show the same first error, with the project file path. A YAML
  error shows only the first issue, for example `line 1: unknown project file field "bogus"`.
  With piped answers, the error starts on its own line after the prompt.
- A missing directory in a mount hint now says `create the directory` instead
  of an unquoted `mkdir -p` command.
- The README is now a short quick start: install, a first run, a minimal
  template (`templates/minimal.yaml.tmpl`) and an entrypoint. Everything else
  moved to a user manual in `manual/`, one page per topic, with the risk of each
  example that grants access written next to it.
- First release: run any program in a bubblewrap sandbox with one project
  file per directory (`--import`, `--edit`), mounts with modes `hide`/`ro`/`overlay`/`rw`/`dev`,
  an allowlist-only network proxy and exposed ports (`--port`). See the README and `manual/`.
- VS Code can run in the sandbox on a Wayland desktop, with Claude Code inside it;
  the starter template has a VS Code part instead of Codex, and templates can use
  `${masen.UserID}` and `${masen.WaylandDisplay}`.
- The starter template's start commands turn off Claude Code's updater inside the
  sandbox, and a link clicked inside no longer starts a browser there.
- Entrypoints: a project file can list commands under `entrypoints:`. Plain `masen`
  runs the only one, or shows a menu to pick one (Up/Down, Enter, Esc cancels).
  `masen --entrypoint NAME` runs one by name. The starter template comes with
  `claude` and `vscode` entrypoints.
- The entrypoint menu always gives the terminal back, also when masen gets
  SIGTERM or SIGHUP (masen then ends by that signal), and arrow keys work on slow
  connections. Its footer names the keys, long names are cut to the screen width,
  and a list taller than the screen is refused with a hint to use `--entrypoint`.
- `--import` and `--edit` check a project file exactly as a run does: a project file
  they save without an error is accepted by the next run. Text that fails a check is
  still saved, so nothing you typed is lost; masen prints the first error and
  exits 125, and the run refuses it until `masen --edit` fixes it. The `edit
  again?` question is gone. Text over 1 MiB is not saved, and your copy is kept.
- If the config directory can't be synced after `--import` or `--edit` saved a
  project file, masen says that the project file is saved but may not survive a crash,
  instead of reporting a plain failure.
- Mounts like `x` and `/path/to/project/x`, and `rw` mounts that overlap masen's
  config directory, are now reported when saving, not only at the next run.
  `--import` refuses a working directory inside masen's config directory before reading the
  template.
- Allow entries such as `a..b` or `a:080` are refused consistently.
- `--mount` works like Docker's `-v`: the value is split at the last
  colon, and an unknown mode such as `.env:rww` is an error that lists the modes.
  A path containing a colon needs an explicit mode, for example `/data/a:b:ro`.
- Entrypoint commands with an empty program or a NUL character, and malformed
  ports such as `::3000` or `[[::1]:8080:3000`, are refused when saving and at
  `--port`; port errors list the three valid forms.
- Clearer errors: `--entrypoint` tells a missing project file, an empty list and an
  unknown name apart and lists up to 10 names; a missing mount suggests
  `masen --edit` or fixing `--mount`, and `mkdir -p` only for paths ending in `/`.
  The summary names the chosen entrypoint. Every masen error starts with `masen:`.
