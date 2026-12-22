# Review fixes 2

## Why
A second review found that an import can lose or copy the wrong settings. It also found that a typed secret can show on the terminal. After this feature, an import keeps the correct text. With piped stdin, a terminal prompt fails immediately and does not wait for a secret. The menu, the exit codes and the manual agree with the real behavior.

## Design
- **Import header:** masen replaces only the text of the header. It keeps a byte order mark at the start, the line ending and all bytes after it. LF, CR, CRLF, U+0085, U+2028 and U+2029 end the header.
- **Directory name:** U+2028 and U+2029 are not control characters, but they end a YAML comment. So a directory name can add grants to the project file. `--import` refuses such a path, as it refuses a control character.
- **Import directory:** masen resolves each link before the `..` that follows it, as the operating system does.
- **No terminal input with piped stdin:** sandbox init takes a controlling terminal only if stdin is a terminal. If stdin is a pipe, a file or `/dev/null`, an open of `/dev/tty` fails immediately with `ENXIO`. A stdout or stderr that is a terminal stays on the pseudo-terminal.
- **Host terminal:** with piped stdin it stays in its normal mode, as now. So pipelines and Ctrl-C work as before. Runs with terminal stdin do not change.
- **Cost:** with piped stdin there are no prompts, no key input, no text through `/dev/tty`, no job control and no signal for a new window size.
- **Exit code:** only a failed lookup gives 127. A failed start after the lookup gives 126.

## Out of scope
- Prompts with piped stdin. Raw mode from the start breaks pipelines: Ctrl-C no longer stops the producer, and the terminal can stay in raw mode.
- Links before `..` in mount paths: masen shows the resolved path in the summary.
- A live test of the token refresh of Claude Code.
- `docs/ARCHITECTURE.md`: the architect changes the terminal text after 02-piped-stdin.

## Tasks

### 01-import-source
- **Status:** to do
- **Goal:** Import the correct project file, and keep its text byte for byte after the header.
- **Touches:** internal/project/import.go and its test, internal/hostrun/import.go and its tests, e2e/import_test.go, manual/import-edit.md
- **Depends on:** none
- **Architecture:** Components (`project`, `hostrun`), Rules, Test commands
- **Done when:**
  - Tests cover each line ending, mixed line endings, and a byte order mark with and without a header. A second import gives the same bytes and one header.
  - A working directory with U+2028 or U+2029 in its path exits 125 and creates no file. The manual quotes the message.
  - An end-to-end import of a CR-only file keeps `ro` and the entrypoint in `--inspect`.
  - `--import ../left/link/..` and its absolute form import the project of `right`, also from a working directory that a link reaches.

### 02-piped-stdin
- **Status:** to do
- **Goal:** Give the program a controlling terminal only if stdin is a terminal, so that a prompt with piped stdin fails immediately.
- **Touches:** internal/sandboxinit/ (sandboxinit.go, integration_test.go), e2e/process_test.go, manual/exit-codes.md
- **Depends on:** none
- **Architecture:** Overview (sandbox init), Components (`term`, `sandboxinit`), Decisions (pseudo-terminal relay), Test commands
- **Done when:**
  - With piped stdin and terminal stdout and stderr, the program reads the pipe, and `/dev/tty` fails before a deadline. stdout is still a terminal.
  - The program has no controlling terminal, also after it opens the pseudo-terminal of stdout without `O_NOCTTY`. It still has its own process group, and a signal to masen reaches that group.
  - `TestControllingTerminalStdoutOnly` expects this new behavior. The tests with terminal stdin stay the same and pass.
  - In a pipeline on a controlling terminal, the settings of the host terminal are the same during and after the run. Ctrl-C ends the whole pipeline, also when the producer writes nothing.
  - The package comment and "Terminal sessions" in the manual give the rule. The manual also gives the costs and the alternative: put the data in a file and use terminal stdin.

### 03-menu-and-exit-code
- **Status:** to do
- **Goal:** Give input after Enter to the program, and return 126 for a missing interpreter.
- **Touches:** internal/menu/, internal/sandboxinit/ (sandboxinit.go, integration_test.go)
- **Depends on:** 02-piped-stdin
- **Architecture:** Components (`menu`, `sandboxinit`), Test commands
- **Done when:**
  - One write of Down, Enter and a line selects index 1 and leaves the whole line unread. Tests cover a line of 11 bytes and one of 101 bytes. Split escape sequences still work.
  - An executable script with a missing interpreter exits 126 with the original error text. A missing name and a missing path exit 127.

### 04-mount-text-and-cleanup
- **Status:** to do
- **Goal:** Explain how programs save a mounted file, repair the coverage run and remove repeated code.
- **Touches:** templates/starter.yaml.tmpl, manual/mounts.md, manual/recipes.md, internal/project/ (project.go, profiles.go, entrypoints.go, tests), internal/hostrun/ (hostrun.go, starter_template_test.go)
- **Depends on:** 01-import-source
- **Architecture:** Components (`project`, `summary`, templates), Rules, Test commands
- **Done when:**
  - `manual/mounts.md` tells the difference between a direct write and a rename, and the risk of a directory mount. The starter and the recipe no longer say that `rw` always keeps a refresh. The recipe has a link to the explanation.
  - `go test -count=1 -cover ./internal/project` passes. The child process changes only the soft limit and restores it.
  - The three null branches of the lists and mappings are gone. Tests show that `mounts: null` adds no mount and `mounts: {".": null}` gives `ro`.
  - `hostrun` makes the summary data and the color one time, with the same order of checks and output.
  - The starter tests read the mounts from the prepared entrypoint. A missing entrypoint or profile gives a clear failure.
