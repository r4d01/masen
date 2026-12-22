# Terminal recovery

## Why
A run can lose its terminal input or never end. After Ctrl-Z, input stops if stdin is not the controlling terminal.
If the terminal output is paused, masen does not end after the program, and only `SIGKILL` stops it.
If the host terminal closes, some programs continue to run without a terminal.

## Design
- **Ctrl-Z without job control:** if stdin is not the controlling terminal of masen, no shell can give the terminal back. masen then resumes the program at once and keeps raw mode. Other runs keep the current job control.
- **End of a run:** masen waits a maximum of 1.5 seconds for the remaining output of all terminals together. Then it restores the terminal and drops the rest.
- **Messages after the run:** masen collects them and writes them in one step, for a maximum of 0.5 seconds. These are the refusals list, a proxy error and a setup failure. The limit applies only if stderr is a terminal. For a pipe or a file, masen waits as before. The exit code does not change if they are dropped.
- **No `O_NONBLOCK` on the host terminal:** the shell and other programs share this flag. A blocked write stays in its goroutine and ends with masen.
- **Closed terminal:** if a host terminal closes, masen closes its side of the related pseudo-terminal. The program then gets the same errors as without masen. Other terminals continue to work.
- **How masen finds a closed terminal:** a hangup or the end of input on stdin, or the error `EIO`. Other write errors do not count, because stdin can be a read-only terminal.
- **Closed terminal during a suspend:** masen does not wait for the foreground of a terminal that is closed. It resumes the program, and the program loses its terminal too.

## Out of scope
- Messages before the run: a paused terminal can still block the summary, as with other programs.
- Output that needs more than 1.5 seconds after the program ends: masen drops the rest.
- A program that ignores `SIGHUP` and does not use the terminal: it continues to run, as without masen.
- A pause during the run: the program waits, as without masen.
- The project file lock (`edit-lock`).

## Tasks

### 01-ctrl-z-without-control
- **Status:** to do
- **Goal:** After Ctrl-Z, the program continues at once if stdin is not the controlling terminal of masen.
- **Touches:** `internal/term/relay.go`, `internal/hostrun/run.go`, `e2e/suspend_test.go`, `manual/exit-codes.md` (*Ctrl-Z, `fg` and `bg`*)
- **Depends on:** none
- **Architecture:** Components, Rules, Test commands, Decisions (pseudo-terminal relay, stop of the program)
- **Done when:** New end-to-end tests pass for `Setsid` without `Setctty`, and for a shell on a different terminal than stdin. Each test sends a new line after the resume and gets the answer. The current tests in `e2e/suspend_test.go` pass without changes.
- **Changelog:** Ctrl-Z no longer stops the input if a launcher gives masen a terminal without job control.

### 02-bounded-stop
- **Status:** to do
- **Goal:** masen ends in a limited time if the terminal output is paused. It restores the terminal and keeps the exit code.
- **Touches:** `internal/term/relay.go`, `internal/term/separate_integration_test.go`, `internal/hostrun/run.go`, `e2e/terminals_test.go`, `manual/exit-codes.md` (*Terminal sessions*), `manual/network.md` (list of refused requests)
- **Depends on:** 01-ctrl-z-without-control
- **Architecture:** Components, Rules, Test commands
- **Done when:** End-to-end tests pause the output with `TCOOFF` and with a terminal that nobody reads. They cover remaining output, a refusals list, and both. masen ends, the exit code and the terminal modes are correct. A slow terminal gets all output that fits in the limit. A full stderr pipe still gets the refusals list. `TestRelayStopWaitIsBoundedForAllTerminals` checks the new limit.
- **Changelog:** masen now ends within about 2 seconds after the program if the terminal output is paused. A slow terminal loses less output at the end of a run.

### 03-closed-terminal
- **Status:** to do
- **Goal:** If a host terminal closes, the program loses its terminal too, so it does not wait forever.
- **Touches:** `internal/term/relay.go`, `internal/term/term_integration_test.go`, `internal/hostrun/suspend.go`, `e2e/terminals_test.go`, `e2e/suspend_test.go`, `manual/exit-codes.md` (*Terminal sessions*)
- **Depends on:** 02-bounded-stop
- **Architecture:** Components, Rules, Test commands, Decisions (pseudo-terminal relay, stop of the program)
- **Done when:** End-to-end tests close the terminal in these cases: no controlling terminal, a program that ignores `SIGHUP`, stdin a pipe, and a suspend after the end of the shell. The run ends in each case. If only the stdout terminal closes, the program gets a write error and its input still works. A read-only stdin terminal still works.
- **Changelog:** A run no longer continues without a terminal after the terminal closes, if the program waits for input or output.
