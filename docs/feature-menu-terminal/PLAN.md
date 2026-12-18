# Reliable entrypoint menu

## Why
The entrypoint menu can leave the terminal in raw mode after SIGTERM or SIGHUP, and an arrow key that arrives in two reads cancels the menu. Choosing an entrypoint must be reliable and must always give the terminal back. Rows must fit any screen, and the footer must say which keys to use.

## Design
- **Input loop:** `menu` waits with `unix.Poll` on stdin and on a wake pipe, and reads stdin only when it is readable. No goroutine reads stdin, so nothing is left reading it when the menu returns.
- **Signals:** `Choose` subscribes to INT, TERM, HUP and QUIT before raw mode. A signal writes to the wake pipe. The menu then clears itself, restores the terminal and returns `Interrupted{Signal}`. `hostrun` resets that signal and sends it to itself, so masen ends by that signal. Ctrl-C as a key still cancels with 125.
- **Keys:** bytes are buffered across reads. An Esc that isn't followed by more bytes within 50 ms is a cancel. `ESC [ A/B` and `ESC O A/B` both work.
- **Footer:** `↑/↓ move · Enter run · Esc cancel · masen --edit changes the list`. The README quote changes with it.
- **Width:** an ASCII character counts as one column and any other character as two. Rows are cut to fit `width-1` columns.
- **Height:** when the rows plus the footer don't fit the screen, `Choose` refuses before raw mode: `masen: the entrypoint menu doesn't fit the terminal; use --entrypoint NAME or give a program` (125). The README quotes this message and a test checks it.
- **`run.go`:** signals are registered before `term.Start` (raw mode). `defer relay.Stop()` follows right after a successful start, and the explicit stop before the refusals stays. The `Forward` comment says that `forward.Listen(nil)` returns a live, empty forwarder.

## Out of scope
- A scrolling menu for lists taller than the screen.
- Exact column widths (no width table, no `golang.org/x/text`).
- Other menu keys (Home/End, typing to search, mouse) and redrawing when the terminal is resized.
- Entrypoint error messages and listing entrypoint names (feature input-errors).
- Moving the README's menu text to `manual/` (feature user-docs).

## Tasks

### 01-input
- **Status:** to do
- **Goal:** `menu` reads in a `unix.Poll` loop with a wake pipe, buffers keys across reads, uses the 50 ms Esc wait and accepts both arrow encodings.
- **Touches:** internal/menu/
- **Depends on:** none
- **Architecture:** Components (`internal/menu`), Test commands
- **Done when:** a chunked-reader test passes for Esc then `[B` 15 ms later (moves down), a lone Esc (cancels), `ESC O B`, Enter, Ctrl-C and EOF.

### 02-layout
- **Status:** to do
- **Goal:** the new footer, two-column cutting for non-ASCII characters, and the height refusal with its 125 message.
- **Touches:** internal/menu/, internal/hostrun/hostrun.go, README.md
- **Depends on:** 01-input
- **Architecture:** Components (`internal/menu`), Test commands
- **Done when:** tests cover wide names on narrow screens (no row wider than `width-1`) and the refusal message as the README quotes it.

### 03-signals
- **Status:** to do
- **Goal:** subscribe before raw mode, return `Interrupted{Signal}`, and `hostrun` re-raises the signal.
- **Touches:** internal/menu/, internal/hostrun/hostrun.go, README.md
- **Depends on:** 02-layout
- **Architecture:** Components (`internal/menu`), Test commands
- **Done when:** a subprocess on a pseudo-terminal shows the same terminal settings before and after Enter, Esc, Ctrl-C, EOF, TERM and HUP; TERM and HUP end masen by that signal; nothing reads stdin afterwards.

### 04-run-cleanup
- **Status:** to do
- **Goal:** the `run.go` items from Design.
- **Touches:** internal/hostrun/run.go
- **Depends on:** none
- **Architecture:** Components (`internal/menu`), Test commands
- **Done when:** a control-listener failure after `term.Start` stops the relay (test), and the integration tests pass.
