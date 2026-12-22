# masen feedback

Reviewed `main` at `c2f31d5` on 2026-12-22. I reproduced five open issues. Fix the Ctrl-Z hang first because it leaves the user without a shell prompt.

## 1. Ctrl-Z leaves the terminal session stuck

**High priority.** In an isolated interactive Bash session, I ran `masen cat` and pressed Ctrl-Z. The kernel stopped `cat`, but masen kept waiting. Bash never regained control. Ctrl-C and a `SIGCONT` sent to masen had no effect. After I sent `SIGCONT` directly to `cat`, the pending interrupt took effect and the prompt returned.

[Sandbox init](../internal/sandboxinit/sandboxinit.go#L202) waits for the program to exit. The [host signal handler](../internal/hostrun/run.go#L89) does not forward `SIGCONT`.

Restore the host terminal when the program stops and return control to the shell. Test that `fg` resumes the program and Ctrl-C then returns the user to the prompt.

## 2. File overlay errors omit the profile name

**Medium priority.** I used an unreadable regular file at `~/notes` and an entrypoint that uses this profile.

```yaml
profiles:
  - name: tools
    mounts: {"~/notes": overlay}
```

The preview succeeded. The launch exited 125 with `permission denied`. The error named the file twice and omitted `profile tools`.

[The bubblewrap argument builder](../internal/bwrap/bwrap.go#L51) still has the mount origin when it reports the error. Include the profile name and preserve the cause. Check that top-level and command-line mounts keep their existing messages.

## 3. The terminal relay sends stderr to stdout

**Medium priority.** I connected stdin to `/dev/null` and stdout and stderr to separate pseudo-terminals. I ran `masen sh -c 'echo ONE-OUT; echo TWO-ERR >&2'`. Both lines appeared on the stdout terminal. Only masen's summary appeared on the stderr terminal.

[The relay](../internal/term/relay.go#L108-L116) gives both streams the same terminal and [selects stdout for output](../internal/term/relay.go#L66-L73). Preserve each destination when the terminals differ. Test both separate and shared terminals.

## 4. The environment summary can show `PWD` as unset

**Low priority.** With `env: [PWD]` in the project file, I ran both commands.

```sh
env -u PWD masen --inspect
env -u PWD masen printenv PWD
```

Both summaries showed `PWD (top level, unset)`. The program printed the working directory. With the default configuration, the summary omits `PWD` entirely.

Account for `PWD` in [the generated environment](../internal/spec/env.go#L19). The [end-to-end test](../e2e/process_test.go#L127) already expects the sandbox to set it. Check the summary with and without a host value.

## 5. A program name can split a launch error across lines

**Low priority.** An entrypoint with `command: ["bad\nname"]` exited 127. The newline in the program name split the diagnostic across two lines.

Escape the program name and the system error in both the [lookup error](../internal/sandboxinit/sandboxinit.go#L218) and the [start error](../internal/sandboxinit/sandboxinit.go#L178). Test that each diagnostic stays on one line and preserves exit codes 127 and 126, respectively.

## Verification

I used Linux arm64, Go 1.27.5 and bubblewrap 0.12.0. The static build, integration tests and end-to-end tests passed. I reproduced the five issues separately with temporary home directories and isolated terminals.
