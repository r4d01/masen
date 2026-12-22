# Terminal sessions

## Why
If the user presses Ctrl-Z in a run, the program stops, but masen continues to wait.
The shell does not get control back, and Ctrl-C has no effect.
If stdout and stderr are different terminals, masen sends the errors of the program to the stdout terminal.
After this feature, Ctrl-Z and `fg` work as they do without masen, and each stream goes to its own terminal.

## Design

**Stop and resume** (only if stdin is a terminal)
- The sandbox init waits for the program with `WUNTRACED`, so it sees a stop as well as an exit.
- Init reports a stop to the host in a new message on the control channel. The message has no payload and no descriptor.
- The host stops the relay input, discards the pending input and restores the terminal. Then it sends `SIGTSTP` to its own process group, so a full pipeline stops.
- After `fg`, masen saves the terminal state again, sets raw mode, copies the window size and sends `SIGCONT` to the full process group of the program.
- After `bg`, masen stops again when it sets raw mode, because it needs the terminal. The process group of the program stays stopped until `fg`.
- If no shell can resume masen, the kernel ignores `SIGTSTP`. masen sees this after a short wait and resumes the full process group of the program immediately.
- If a signal such as `SIGTERM` wakes masen, masen forwards it and resumes the full process group of the program before it uses the terminal. So `kill %1` ends a stopped run.
- The proxy and the exposed ports do not answer while masen is stopped.

**Separate terminals**
- The relay opens one pseudo-terminal for each different host terminal, not one for all streams.
- The output of a pseudo-terminal goes to its own host terminal. Streams that share a terminal also share a pseudo-terminal, so their order stays the same.
- The relay compares terminals by their device number (`TIOCGDEV`). Thus `/dev/tty` and `/dev/pts/N` can be the same terminal.
- The terminal on stdin stays the controlling terminal. Text that the program writes to `/dev/tty` goes there.

## Out of scope
- A program that continues to run in the background after `bg`. masen needs the terminal, so it stops again.
- Job control if stdin is not a terminal. The behaviour stays as it is now.
- A stop signal that another process sends directly to masen, for example `kill -STOP`. masen cannot restore the terminal before a `SIGSTOP`.
- An immediate size update for a second terminal. The kernel reports a new size only for the controlling terminal.
- The overlay error, the `PWD` summary and the launch error on more than one line. The feature `clear-diagnostics` corrects them.

## Tasks

Each task also passes the lint, unit, integration and end-to-end commands.

### 01-report-stop
- **Status:** to do
- **Goal:** The sandbox init sees each stop of the program and reports it to the host. masen does not act on the report yet.
- **Touches:** internal/control/, internal/sandboxinit/
- **Depends on:** none
- **Architecture:** Components, Test commands
- **Done when:**
  - The host side receives one report for each stop. It refuses a report with a payload or a descriptor.
  - A program that stops, resumes and exits gives the correct exit code: its own code, or 128+N for a signal.
  - After `SIGCONT` through the control channel, the program and its child process both run again.
  - Init sends no report if stdin is not a terminal.

### 02-suspend-resume
- **Status:** to do
- **Goal:** Ctrl-Z returns control to the shell, and `fg` resumes the program.
- **Touches:** internal/term/, internal/hostrun/, e2e/, manual/exit-codes.md
- **Depends on:** 01-report-stop
- **Architecture:** Overview, Components, Test commands
- **Done when:** end-to-end tests with an interactive Bash show these results:
  - Ctrl-Z in `masen cat` shows the prompt and restores the terminal modes. After `fg`, `cat` copies input, and Ctrl-C shows the prompt. A second Ctrl-Z also works.
  - After `fg`, a program and its child process both run again.
  - A program that sets raw mode without echo stops. The shell has its initial modes. After `fg`, the program still has its own modes and reads one key without Enter.
  - `kill %1` ends a stopped run, and no process of the run stays. This test passes 20 times in sequence.
  - After `bg`, the job stops again, and `fg` then resumes it.
  - Without a shell that can resume masen, the program continues after Ctrl-Z.
  - `manual/exit-codes.md` tells what Ctrl-Z, `fg` and `bg` do, and that the proxy and the ports wait during a stop.

### 03-separate-terminals
- **Status:** to do
- **Goal:** Each stream of the program goes to its own host terminal.
- **Touches:** internal/term/, e2e/, manual/exit-codes.md
- **Depends on:** 02-suspend-resume
- **Architecture:** Overview, Components, Test commands
- **Done when:**
  - With stdout and stderr on two terminals, each terminal gets only its own stream, without an extra carriage return.
  - With both streams on one terminal, the output keeps its order.
  - `/dev/tty` and `/dev/pts/N` of one terminal share a pseudo-terminal.
  - With stdin and stdout on two terminals, text for `/dev/tty` goes to the stdin terminal. Ctrl-Z and `fg` work and restore the modes.
  - `manual/exit-codes.md` describes one pseudo-terminal for each terminal.
