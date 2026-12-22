# masen feedback

Reviewed `main` at `c2f31d5` on 2026-12-22. I reproduced five issues. The feature `terminal-sessions` (merge `a20029c`) resolved issues 1 and 3. Issues 2, 4 and 5 are open and keep their numbers.

## 2. File overlay errors omit the profile name

**Medium priority.** I used an unreadable regular file at `~/notes` and an entrypoint that uses this profile.

```yaml
profiles:
  - name: tools
    mounts: {"~/notes": overlay}
```

The preview succeeded. The launch exited 125 with `permission denied`. The error named the file twice and omitted `profile tools`.

[The bubblewrap argument builder](../internal/bwrap/bwrap.go#L51) still has the mount origin when it reports the error. Include the profile name and preserve the cause. Check that top-level and command-line mounts keep their existing messages.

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

Escape the program name and the system error in both the [lookup error](../internal/sandboxinit/sandboxinit.go#L244) and the [start error](../internal/sandboxinit/sandboxinit.go#L182). Test that each diagnostic stays on one line and preserves exit codes 127 and 126, respectively.

## Verification

I used Linux arm64, Go 1.27.5 and bubblewrap 0.12.0. The static build, integration tests and end-to-end tests passed. I reproduced the five issues separately with temporary home directories and isolated terminals.
