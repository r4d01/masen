# Exit codes and errors

## Codes

| Code | Meaning |
|---|---|
| the program's own | The program ran and exited. |
| 128+N | The program was killed by signal N. |
| 126 | The program was found but cannot be started. For example, it has no execute permission, it is a directory, or it is a script whose interpreter is missing. |
| 127 | The program was not found on the sandbox's `PATH`. The search skips a file without execute permission, so such a file gives 127. An explicit path to that file, for example `./tool`, gives 126. |
| 125 | masen's own error: usage error, no entrypoint chosen, bad or unsafe project file, missing path, refused mount, unsafe working directory, replaceable executable, missing `bwrap`, or the sandbox could not be set up (bubblewrap's error output is shown). Also every `--edit` and `--import` failure, including a refusal and a save that fails a check. |

`masen --help` prints the examples and the usage to stdout and exits 0.

`--edit` and `--import` can return 125 also after they write the project file. See [editing outcomes](import-edit.md#exit-codes) to find your text.

## 125 is not proof of a masen failure

A program can exit 125 and can print a line that starts with `masen:`. The prefix helps a person read stderr. A script cannot use either the prefix or the exit code to identify the source of the failure with certainty.

All of masen's own output (warning, summary, refusals, errors) goes to stderr, so the program's stdout stays clean.

## Signals

In a run, `SIGINT`, `SIGTERM`, `SIGHUP` and `SIGQUIT` sent to masen are forwarded to the program. In the entrypoint menu they end masen by that signal. If a launcher ignored the signal, masen cannot end by it and the exit code is 128 plus the signal number. `SIGQUIT` always gives exit code 131. If stdin is not a terminal, masen also forwards `SIGCONT`, so that it resumes a program that stopped itself. `--edit` and `--import` handle them as described in [import-edit.md](import-edit.md).

## Terminal sessions

The terminal on stdin decides what the program gets.

masen allocates one pseudo-terminal for each host terminal. Streams that use the same terminal share one pseudo-terminal, also if the paths differ (for example `/dev/tty` and `/dev/pts/3`), so their output keeps its order. If stdout and stderr are two terminals, each terminal gets only its own stream. The program has one controlling terminal at most, the terminal on stdin. Text that the program writes to `/dev/tty` goes there. masen copies the window size of a second terminal at the next size change of the terminal on stdin.

- **Stdin is a terminal:** masen gives the program the slave side of the pseudo-terminal of stdin as its controlling terminal. Only this terminal is in raw mode and sends input. The program runs as its foreground process group. So `/dev/tty`, password prompts and job control work. Window size changes are copied, and the program gets the signal `SIGWINCH`. When the program exits, masen waits briefly, discards pending input (answers to escape-sequence queries and anything typed ahead, so none reaches your shell) and restores the terminal.
- **Stdin is a pipe, a file or `/dev/null`:** the program gets no controlling terminal. An open of `/dev/tty` fails at once, so a prompt cannot wait for a secret. A stdout or stderr that is a terminal stays a terminal, and masen copies its size. Two such terminals get two pseudo-terminals. The host terminal stays in its normal mode, so Ctrl-C ends the whole pipeline as usual. masen does not discard the pending input of the terminal, because it did not read it. The next reader gets that input, also late replies of the terminal. So masen can also finish as a background job.

If stdin is a read-only terminal (for example `masen PROGRAM </dev/tty`) and neither stdout nor stderr is that terminal, masen opens the terminal again for writing. The text that the program writes to `/dev/tty` then shows on the terminal, also if you redirect stdout and stderr. If masen cannot open the terminal, or the new descriptor is another terminal, the run starts and masen drops this output without a message. Input still works.

A host terminal can stop its output. This is the case after Ctrl-S on a terminal that is not in raw mode, for example the stdout terminal if stdin is a pipe, a file or another terminal. It is also the case if the program behind the terminal does not read. At the end of a run, masen then uses these limits:

- **Output:** masen waits a maximum of 1.5 seconds for the remaining output of all terminals together. Then it restores the terminal and drops the rest. A slow terminal gets all output that it reads in this time.
- **Messages after the run:** these are the list of refused requests, a proxy error and a setup failure. masen writes them in one step and waits a maximum of 0.5 seconds. It drops them if the terminal does not accept them.
- **Stderr is a pipe or a file:** masen waits for the reader without a limit, so `masen PROGRAM 2>&1 | less` keeps the list.
- **Exit code:** it does not change.

If the terminal stops its output during the run, the program waits, as without masen. If stdin is a terminal, masen puts it in raw mode, so Ctrl-S goes to the program and not to the host terminal.

A host terminal can also close during the run, for example if the terminal window closes. masen then closes its side of the related pseudo-terminal. The program loses its terminal as it does without masen: its reads and writes fail. It gets `SIGHUP` if the terminal is its controlling terminal.

- **How masen finds a closed terminal:** the terminal on stdin reports a hangup or the end of input, or a write to a terminal fails with the error `EIO`. After another write error, the program keeps its terminal.
- **Other terminals:** they continue to work. If only the stdout terminal closes, the program gets a write error and its input still works.
- **During Ctrl-Z:** masen does not wait for the foreground of a closed terminal. It resumes the program, and the program loses its terminal too.
- **A program that ignores `SIGHUP`:** it continues to run if it does not use the terminal, as without masen.

The host terminal never enters the sandbox, so `TIOCSTI` input injection reaches only the sandbox's own terminal.

With piped stdin, prompts and other text through `/dev/tty` do not work. There is also no key input and no `SIGWINCH` signal. Ctrl-Z works, but with the limits in the next section. A program can still write a prompt to stderr and read the answer from stdin, but the answer is then the piped data. To keep these functions, put the data in a file and keep terminal stdin. Do not use `masen PROGRAM < data.txt`, because stdin is then a file. Use `masen sh -c 'PROGRAM < data.txt'` instead.

## Ctrl-Z, `fg` and `bg`

Ctrl-Z stops the process group of the program, as without masen. A process in a different process group can continue to change files while the shell shows the job as stopped. For example, `timeout` uses a different process group, but `timeout --foreground` does not.

If stdin is a terminal, Ctrl-Z works as without masen.

- **Ctrl-Z:** the process group of the program stops. masen restores the terminal modes, discards the pending input and stops itself. The shell shows the prompt.
- **`fg`:** masen sets raw mode again, copies the window size and resumes the process group of the program. The program keeps its own terminal modes.
- **`bg`:** masen needs the terminal, so it stops again. The process group of the program stays stopped until `fg`.
- **`kill %1`:** the signal ends the stopped run. masen forwards the signal and resumes the process group of the program at once. When the program ends, all other processes of the run end too, also those in a different process group. If the program survives the signal, masen waits for the foreground and then sets raw mode again.
- **Stdin is not the controlling terminal of masen:** no shell can give the terminal back. This is the case if a launcher starts masen with `setsid` and no controlling terminal, or if the shell works on another terminal. masen does not stop. It resumes the program at once and keeps raw mode.
- **No shell can resume masen:** this is the case if masen leads an orphaned process group. masen waits briefly and then resumes the program.

The proxy and the exposed ports do not answer while masen is stopped.

### If stdin is a pipe, a file or `/dev/null`

masen stops the process group of the program first and then itself.

- **Ctrl-Z:** masen stops the program and waits a maximum of 500 ms for it to stop. Then masen stops itself. A program that stopped itself before is already stopped, so masen stops after the 500 ms.
- **`fg` and `bg`:** masen resumes the process group of the program. After `bg`, the program continues in the background, because masen does not need the terminal.
- **Signal while masen waits:** masen does not stop. It forwards the signal and resumes the program, so that `SIGTERM` can end the run.
- **Pipeline:** only masen stops. The other programs of the pipeline get Ctrl-Z from the terminal. A program that ignores it continues.
- **A program that stops itself:** it stays stopped, as without masen.
- **No shell can resume masen:** the stop has no effect, and the program continues.
- **`SIGTSTP` ignored at the start of masen:** masen keeps ignoring it, so Ctrl-Z does not stop masen or the program.
- **Stopped job:** the shell can show it as `Stopped (tty output)`.

## Reserved names

`__init` and `__connect` are masen's internal roles inside the sandbox, so a program literally named `__init` or `__connect` cannot be started directly.

## Directories that masen refuses as the working directory

The home directory and every directory above it, `/`, `/usr`, `/etc`, `/proc`, `/dev`, `/sys`, `/run` and `/tmp` itself. Work in a working directory below your home. The check uses the physical path, symlinks resolved. The exit code is 125. With `--workdir`, you can start masen in one of these directories if `PATH` is a different directory.

## Where to find an error

- Entrypoint and usage errors: [entrypoints.md](entrypoints.md).
- Errors of `--import` and `--edit`, including the project file checks on save: [import-edit.md](import-edit.md).
- `--import` and `--edit` take no other option except `--workdir`: with `--mount`, `--port`, a program or each other it is a usage error (125) that names the first one, for example `masen: --import takes no other option except --workdir. Try masen --help`. A mode in `--workdir PATH:MODE` is also a usage error: `masen: --import takes no mode for --workdir. Try masen --help`. For a path with a colon, use `cd`. `--import` without a value, or with an empty one, is `masen: --import needs a template file, a URL or a directory`.
- A `--mount` value whose last part is not a mode: `masen: --mount "/data/a:b": "b" is not a mount mode (use hide, ro, overlay, rw or dev); a path containing a colon needs an explicit mode, for example PATH:ro`.
- A configured path that does not exist: `masen: mount "~/x": /home/you/x does not exist; create it, or fix the entry with masen --edit` for a project file entry, or `...; create it, or fix or drop this --mount` for `--mount`. A path written with a trailing `/` ends in `; create the directory, or fix ...` instead of `create it`; files and sockets never get that text. For a profile entry: `masen: profile vscode: mount "~/x": /home/you/x does not exist. Check the path or update the profile with masen --edit`. With a trailing `/` it ends with `Create the directory or update the profile with masen --edit`. Example:

```
masen: mount "missing files/": /home/you/project/missing files does not exist; create the directory, or fix or drop this --mount
```
