# masen feedback

Reviewed `main` at `b947a4f` on 2026-12-23. **All five cases from the [last review](https://github.com/r4d01/masen/blob/275a3121e1b147a3bd82936c8e200c57669bc97b/docs/FEEDBACK.md) passed.** Three other terminal cases remain open. Fix the first one before relying on Ctrl-Z during a run that writes to the host.

## 1. The program can still change files while Bash reports a stopped job

**High priority.** With redirected stdin, Ctrl-Z stopped masen. The program inside bubblewrap continued to run. I created a file called `go` only after Bash returned the prompt. The program then created `result` while `jobs` still showed `Stopped`.

In interactive Bash, run this command in an empty test directory.

```sh
masen sh -c 'echo READY; while [ ! -e go ]; do sleep 0.05; done; echo ran > result' </dev/null
```

Press Ctrl-Z after `READY` appears. At the prompt, run `touch go` and then `jobs`. Check for `result` before `fg`. Then run `fg` to let the job finish. Use a fresh directory for each case.

| Command | Did `result` appear before `fg`? |
| --- | --- |
| Plain `sh` with `</dev/null` | No |
| masen with terminal stdin | No |
| masen with `</dev/null` | Yes, twice in two trials |
| `printf 'input\n' \| masen …` | Yes, twice in two trials |

[The host](../internal/hostrun/run.go#L97) does not catch `SIGTSTP`. It starts [bubblewrap in a separate process group](../internal/hostrun/run.go#L121). With redirected input, the host terminal sends Ctrl-Z to the shell's foreground group. The sandbox program gets no stop signal. The [manual](../manual/exit-codes.md#L67) mentions the lack of job control. It does not explain that writes continue after the prompt returns.

**Suggested fix.** Keep redirected stdin as a pipe or file. Use the existing control channel to coordinate the stop.

1. With redirected stdin, catch `SIGTSTP`. Request `SIGSTOP` for the program group through `l.SendSignal`. Track the pending request.
2. In [waitProgram](../internal/sandboxinit/sandboxinit.go#L212), use `WUNTRACED` also for redirected input. Report a requested stop through `SendStopped`. Keep [unrequested stops](../internal/sandboxinit/integration_test.go#L586) separate.
3. Wait for the report or process exit before stopping masen. On resume, forward any pending termination signal and continue the program group.

The temporary build used [stopSelf](../internal/hostrun/suspend.go#L173) with `SIGTTOU` after the report. This avoided catching its own `SIGTSTP`. It left the host terminal settings alone. With the temporary build, both redirected cases waited for `fg`.

Extend [the Bash tests](../e2e/suspend_test.go#L237) with both redirected cases. Use `s.waitStopped("sh", true)` before opening the gate. Check the contents after `fg` and test `kill %1` separately. Cover termination while a stop request is pending.

Until the fix ships, add this warning to [Ctrl-Z](../manual/exit-codes.md#L56).

> With redirected input, the program can continue to change files after the shell reports a stopped job. Keep stdin on the terminal when you need Ctrl-Z.

## 2. A read-only input terminal loses prompts and can block the program

**Medium priority.** In an isolated Bash session, I redirected stdout and stderr to a file. The first command lost the prompt. The second showed it. Both exited 0.

```sh
masen sh -c 'echo PROMPTED >/dev/tty' </dev/tty >run.log 2>&1
masen sh -c 'echo PROMPTED >/dev/tty' <>/dev/tty >run.log 2>&1
```

A program waiting for an answer can appear frozen. With 64 KiB of output to `/dev/tty`, the first case blocked until Ctrl-C. The second finished.

[ptyFor](../internal/term/relay.go#L148) uses stdin for output when no other descriptor refers to that terminal. A write to read-only stdin fails with `EBADF`. [copyOut](../internal/term/relay.go#L234) then exits. Nobody drains the pseudo-terminal.

After [assigning the streams](../internal/term/relay.go#L104), check `outIsStdin` and the access mode from `F_GETFL`. If stdin is read-only, open a separate writer for that same terminal. The temporary build used this call.

```go
name := fmt.Sprintf("/proc/self/fd/%d", p.out.Fd())
w, err := os.OpenFile(name, os.O_WRONLY|unix.O_NOCTTY, 0)
```

Check the error and compare `TIOCGDEV` with `p.id` before using `w`. If this fails, refuse setup and restore the terminal. Let the output copier close only the extra writer. Keep stdout and stderr on their requested destinations.

Extend [the read-only stdin test](../internal/term/term_integration_test.go#L549). Read the prompt on `inM`, send the answer and check delivery. Drain a 64 KiB write and check completion. Add this example to [Terminal sessions](../manual/exit-codes.md#L31).

> To keep prompts visible when you redirect both output streams, use `<>/dev/tty` for stdin.

## 3. A stopped noninteractive program cannot receive a resume request

**Medium priority.** I ran `masen sh -c 'kill -STOP $$; echo resumed; exit 42' </dev/null` with no controlling terminal. I waited for the child to enter state `T`. Sending `SIGCONT` to masen left it stopped. In a separate run, `SIGTERM` followed by `SIGCONT` also left it stopped. Both tests required forced cleanup.

[The forwarding loop](../internal/hostrun/run.go#L143) discards `SIGCONT` outside the interactive suspend path. For redirected stdin, forward it to the program group. Keep the existing interactive handling. For example, after handling the stop request in section 1, use this condition for ordinary signals.

```go
if redirected || s != syscall.SIGCONT {
	sendSignal(l, s)
}
```

Add both cases to [the process tests](../e2e/process_test.go#L184). Wait for the stopped state before sending signals. The temporary build printed `resumed` and exited 42 in the first case. It exited 143 without printing `resumed` in the second.

Add this sentence to [Signals](../manual/exit-codes.md#signals) after the change. “With redirected stdin, masen also forwards `SIGCONT` to the program group.”

## Verification

- Ctrl-Z, `fg` and Ctrl-C worked with `masen cat` on a terminal. Separate output terminals received only their own streams.
- The error for an unreadable overlay file named its profile. `PWD` matched the working directory with a missing or stale host value. Launch errors stayed on one line with exits 126 and 127.
- Import errors omitted the dummy credentials and query. YAML null items gave the line number. A wrong mount type named its profile. The shorter terminal test passed. The architecture document now explains the header restrictions.
- A second `--edit` was refused while the first held the lock. Preview worked during the edit. The first save persisted and the next edit succeeded.
- On Linux arm64 with Go 1.27.5 and bubblewrap 0.12.0, formatting, vet, unit tests, integration tests and static Linux builds for amd64 and arm64 passed. Six packages passed 20 integration runs each.
- The checkout and a temporary Go overlay each passed the integration suite and 125 top-level end-to-end tests. Two ownership subtests were skipped because this account cannot change ownership. The background helper ran through its parent test.
- The overlay tested the examples outside the checkout. The fixes still need regression tests in the repository. I did not run the race detector or `govulncheck`.

## Optional simplifications

Keep these changes separate from the terminal fixes. Start with the flag parser. The five examples together removed 99 lines from five production files in a temporary Go overlay. The counts include comments. This separate overlay passed the integration suite and 125 top-level end-to-end tests, with the same skips as above.

### A. Keep option handling in one place

[flags.go](../internal/hostrun/flags.go#L52) defines four types to count uses, remember the first command and preserve error messages. Replace them with local counters, a `firstCommand` string and `FlagSet.BoolFunc` for `--edit`. Use one helper for the four options that take a value.

```go
valueFlag("mount", errMountNeedsPath, func(v string) { mounts = append(mounts, v) })
valueFlag("entrypoint", errEntrypointNeedsName, func(v string) {
	o.entrypoint = v
	entrypointCount++
})
```

Have `valueFlag` register `fs.Func` and record the missing-value error by option name. Reuse that error for an empty argument and an omitted argument. Record `edit` as the first command only when its value is true. Keep [the order tests](../internal/hostrun/flags_test.go#L124).

This reduced `flags.go` from 290 to 211 lines. I compared 30,784 argument lists. Successful options, error text and help detection matched.

### B. Reuse grants for entrypoints without profiles

[prepareProject](../internal/hostrun/checks.go#L115) repeats the top-level preparation and filesystem checks for every entrypoint with no `use` list. Add this at the start of the entrypoint loop.

```go
if len(ep.Use) == 0 {
	pf.entrypoints[ep.Name] = pf.top
	continue
}
```

Keep the checks for every profile, including unused profiles. Keep [the test that `Build` leaves prepared mounts unchanged](../internal/spec/mountpath_test.go#L197).

With 20 entrypoints and one read-only mount, median preparation time fell from 1.48 ms to 0.085 ms across three runs. This measures only `prepareProject`.

### C. Build the environment in priority order

[buildEnv](../internal/spec/env.go#L77) repeatedly scans the host environment and uses three maps to handle duplicates and origins. Parse `NAME=VALUE` once in [Build](../internal/spec/build.go#L36). Use `strings.Cut` and assign `host[name] = value` so the last assignment wins.

Use one `seen` set. Add masen's variables first, then explicit names with their origins, then any remaining safe defaults. For example, an explicitly listed `TERM` keeps its profile name. Keep the order of missing names and the final sort. I compared values, origins and missing names across 14,336 cases. All matched.

### D. Index mounts by destination

[Build](../internal/spec/build.go#L121) records whether a destination exists, then searches the mounts again. Use `map[string]int`. Set `byDest[r.mount.Dest] = len(mounts)` just before appending each configured mount. Apply [the replacement rules](../internal/spec/build_test.go#L502) before sorting.

```go
if i, ok := byDest[d.Dest]; ok {
	mounts[i].Replaced = true
	mounts[i].Hidden = d.Hidden
	continue
}
```

### E. Validate saved text in one place

[session.save](../internal/hostrun/session.go#L188) has two calls to `checkText`. After a directory sync error, the file is already in place. Record the warning with `code = failf(...)` and continue to the common validation. Return early for conflicts and write failures. Print the success line only when `code == 0`. Keep [both diagnostics when sync and validation fail](../internal/hostrun/edit_integration_test.go#L811).
