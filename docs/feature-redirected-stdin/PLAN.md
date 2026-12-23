# Redirected stdin

## Why
With redirected stdin, Ctrl-Z stops masen, but the program in the sandbox continues and can change files on the host.
A program that stopped itself in such a run does not continue after `SIGCONT`.
If stdin is a read-only terminal and both outputs are redirected, prompts to `/dev/tty` are lost and a large write blocks the program.

## Design
"Redirected stdin" means that stdin is not a terminal. Runs with a terminal on stdin keep their current job control.
- **Ctrl-Z:** masen catches `SIGTSTP` only with redirected stdin. It sends `SIGSTOP` to the program group and waits for the stop report. Then it stops too.
- **Time limit:** masen waits a maximum of 500 ms for the report. If the limit expires, masen stops anyway, because a program cannot ignore `SIGSTOP`. The usual cause is a program that was already stopped: it sends no second report.
- **Signal during the wait:** masen does not stop. It forwards the signal and resumes the program, so that `SIGTERM` can end the run.
- **Only masen stops:** masen sends the stop signal to itself, not to its process group. Ctrl-Z already reached the other programs of the pipeline.
- **Resume:** after `fg` or `bg`, masen resumes the program group. After `bg`, the run continues, because masen does not need the terminal. If no shell can resume masen, the stop has no effect and masen resumes the program.
- **A program that stops itself:** it stays stopped, as without masen. masen forwards `SIGCONT` to the program group.
- **Read-only terminal on stdin:** if neither stdout nor stderr is the same terminal, masen opens that terminal again for writing. It uses the new descriptor only if the device number is the same.
- **No writer:** if this fails, the run starts, and masen reads and drops the output to `/dev/tty` without a message. The manual states this.

## Out of scope
- `SIGSTOP` sent to masen: no program can catch it, so the sandbox program continues.
- A program that moves its child processes to other process groups: masen signals only the program group.
- `/dev/tty` with redirected stdin: it still fails at once.
- The simplifications from the review.

## Tasks

### 01-stop-redirected
- **Status:** done
- **Goal:** With redirected stdin, Ctrl-Z stops the program and then masen. `fg` and `bg` resume the run.
- **Touches:** `internal/hostrun/run.go`, `internal/hostrun/suspend.go` and their tests, `internal/sandboxinit/`, `e2e/suspend_test.go`, `manual/exit-codes.md` (*Terminal sessions*, *Ctrl-Z, `fg` and `bg`*)
- **Depends on:** none
- **Architecture:** Components, Rules, Test commands, Decisions (stop of the program). *Design* replaces the statements there about stop reports and stops with redirected stdin.
- **Done when:** Tests pass for these cases:
  - With `</dev/null` and with a pipe, the program changes no file between the prompt and `fg`. It continues after `fg`.
  - After `bg`, the program continues in the background. `kill %1` on a stopped job leaves no process of the run.
  - If no stop report arrives, masen stops after the time limit. Ctrl-Z also works for a program that stopped itself before.
  - `SIGTERM` during the wait for the report: masen does not stop, and the signal ends the run.
  - In a pipeline with a program that ignores `SIGTSTP`, masen stops and the other program continues.
  - If no shell can resume masen, the program continues after Ctrl-Z.
  - A program that stops itself stays stopped. The current tests in `e2e/suspend_test.go` pass without changes.
- **Changelog:** Ctrl-Z now also stops the program if stdin is a pipe, a file or `/dev/null`. Before, the program continued and could change files.

### 02-forward-cont
- **Status:** done
- **Goal:** With redirected stdin, masen forwards `SIGCONT` to the program group.
- **Touches:** `internal/hostrun/run.go`, `e2e/process_test.go`, `manual/exit-codes.md` (the paragraph about forwarded signals)
- **Depends on:** 01-stop-redirected
- **Architecture:** Rules, Test commands
- **Done when:** End-to-end tests wait until the program is stopped. `SIGCONT` to masen then resumes it, and it exits with 42. `SIGTERM` and then `SIGCONT` give exit code 143, and the program does not continue its script.
- **Changelog:** With redirected stdin, `SIGCONT` to masen now resumes a program that stopped itself.

### 03-read-only-stdin
- **Status:** done
- **Goal:** Prompts to `/dev/tty` show, and large writes complete, if stdin is a read-only terminal and both outputs are redirected.
- **Touches:** `internal/term/relay.go`, `internal/term/term_integration_test.go`, `manual/exit-codes.md` (*Terminal sessions*)
- **Depends on:** 02-forward-cont
- **Architecture:** Components (`internal/term`), Rules, Test commands, Decisions (pseudo-terminal relay)
- **Done when:** Integration tests pass for these cases:
  - A prompt arrives on the host terminal, and the answer reaches the program.
  - A write of 64 KiB completes and arrives in full.
  - If masen cannot open a writer, or its device number is different, the run starts. A write of 64 KiB completes, its output is dropped, and input still works.
  - Stdout and stderr keep their destinations. The manual describes the dropped output.
- **Changelog:** Prompts to `/dev/tty` now show if stdin is a read-only terminal and both outputs are redirected. Before, they were lost, and a large write blocked the program.

### 04-stop-after-run
- **Status:** to do
- **Goal:** With redirected stdin, Ctrl-Z also stops masen after the program ended. One `fg` is always sufficient.
- **Touches:** `internal/hostrun/run.go`, `internal/hostrun/suspend.go`, `e2e/suspend_test.go`, `internal/term/term_integration_test.go`
- **Depends on:** 03-read-only-stdin
- **Architecture:** Overview (host side), Rules, Test commands, Decisions (stop of the program, time limit for terminal output)
- **Done when:** Tests pass for these cases:
  - The program ended, and masen waits for the reader of a full stderr pipe. Ctrl-Z stops masen, and the shell shows the prompt. After `fg`, masen writes its messages when the reader continues, and the exit code does not change.
  - A second Ctrl-Z during the wait for the stop report does not stop the run again after `fg`.
  - `SIGTERM` during the wait: the test also checks that masen did not stop.
  - With a read-only stdin terminal, stdout and stderr keep their destinations.
  - After a write error other than `EIO`, the program keeps its terminal. The test causes a real write error.
- **Changelog:** none, because these errors were never in `main`.
