# Review fixes 3

## Why
A third review found that a mount can give the program a different file from the one that the user named. It also found that masen can stop as a background job. After this feature, masen mounts the named file or refuses the path. Background jobs finish, executable files stay executable in an overlay, and an import does not save mixed encodings.

## Design
- **Mount paths:** `spec` keeps the absolute path before cleaning (the spelling) and the clean destination. The rules for conflicts and refused paths use the clean destination, as now.
- **All spellings:** a merge of two entries keeps each spelling with its path as written and its origin. `Build` checks each one, so a second spelling cannot escape the check. A merge must not change the `Prepared` value that it starts from.
- **Host checks:** they stay in `Build`. `PrepareSources` and a save do not read the files of the mounts.
- **Target check:** `Build` resolves the spelling as the operating system does. If the spelling has `..`, `Build` also resolves the clean destination and compares the two resolved paths. A different or missing clean target gives `mount "PATH" changes target after cleaning. Use the direct path`.
- **Not a directory:** a component or a trailing slash after a file that is not a directory gives `mount "PATH": FILE is not a directory`.
- **Links:** the link checks use the links of both paths. So masen also refuses a link in a writable directory before `..`.
- **Terminal cleanup:** masen discards queued input only if stdin is a terminal. An output-only run leaves queued input, also late terminal replies, for the next reader.
- **File overlay:** if the user can execute the open file, `--perms 0700` comes immediately before `--bind-data`. In all other cases, also if the check fails, the copy keeps mode `0600`.
- **Import:** the new header is UTF-8. So `--import` refuses a UTF-16 byte order mark and a working directory path that is not UTF-8. It refuses them before the editor opens.
- **At the finish, by the planner:** the signals, exit code and prompts line in `README.md`, and the changelog. The changelog must say "UTF-8 byte order mark".

## Out of scope
- Conversion of UTF-16 text on import.
- Exit codes: the lookup on `PATH` stays as it is. Only the manual changes.
- A home directory path (`HOME`) that has `..` after a link.

## Tasks

### 01-mount-paths
- **Status:** to do
- **Goal:** Mount the file that the user named, or refuse the path.
- **Touches:** internal/spec/ (paths.go, symlink.go, build.go, tests), e2e/mount_paths_test.go (new), manual/mounts.md
- **Depends on:** none
- **Architecture:** Components (`spec`), Rules, Decisions (one preparation step), Test commands
- **Done when:**
  - `../left/link/../notes` exits 125 in preview and launch if the targets are different. Tests cover relative, absolute and `~/` paths with `--mount`, and YAML mounts.
  - A second spelling with the same destination and mode is also refused, in the project file and with `--mount`. The error names that spelling.
  - `../left/missing/../notes`, `notes/`, `notes/.` and `notes/../notes` exit 125 if `missing` does not exist and `notes` is a file. The hint for a missing path stays the same.
  - `../right/sub/../notes` works if `sub` is a real directory. The current link tests pass, and a test covers a link in a writable directory before `..`.
  - The manual quotes the two new messages, and tests check the quotes.

### 02-background-jobs
- **Status:** to do
- **Goal:** Let an output-only run finish in the background, and explain the terminal and exit code rules.
- **Touches:** internal/term/ (relay.go, term_integration_test.go), e2e/process_test.go, manual/exit-codes.md
- **Depends on:** none
- **Architecture:** Components (`term`), Decisions (pseudo-terminal relay), Test commands
- **Done when:**
  - With stdin from `/dev/null` and output on the terminal, masen exits 0 in a background process group. The test uses `waitpid` with `WUNTRACED` and gives no foreground handoff.
  - An output-only relay leaves a queued line for the next reader. The interactive flush test stays the same and passes, and the output drain stays.
  - The comments of `Stop` and "Terminal sessions" in the manual give the rule for queued input.
  - The manual tells that a search on `PATH` skips files without execute permission (127), and that an explicit path to such a file gives 126.

### 03-overlay-executables
- **Status:** to do
- **Goal:** Keep an executable file executable when it is mounted alone with `overlay`.
- **Touches:** internal/bwrap/ (bwrap.go, args_test.go), e2e/filesystem_test.go
- **Depends on:** none
- **Architecture:** Components (`bwrap`), Test commands
- **Done when:**
  - `masen --mount demo:overlay ./demo` runs a `0755` script. A `0644` source stays non-executable.
  - Tests check that `--perms 0700` is immediately before `--bind-data` only for the executable file. The check uses the open file, not its path.
  - The mode and the contents of the host file do not change. The file cases of `TestFSMountModesFile` do not need directory overlay support.

### 04-import-and-test-port
- **Status:** to do
- **Goal:** Refuse an import that would mix encodings, and remove the fixed port from a test.
- **Touches:** internal/project/ (import.go, import_test.go), internal/hostrun/hostrun_test.go, e2e/import_test.go, manual/import-edit.md
- **Depends on:** none
- **Architecture:** Components (`project`, `hostrun`), Rules, Test commands
- **Done when:**
  - UTF-16 sources in both byte orders exit 125 with `--import needs UTF-8 text. Convert the UTF-16 source first`. No editor starts and no file is created.
  - A working directory with byte `0xff` in its name exits 125 with `--import needs a UTF-8 working directory path`, also with no editor and no file.
  - The manual quotes both messages and says "UTF-8 byte order mark". Tests check the quotes. The current UTF-8 import tests pass.
  - `profileProject` uses `freeTCPPort`. `TestEntrypointGetsItsProfiles` passes while port 18081 is busy.
