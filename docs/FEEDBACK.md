# masen feedback

Verified `main` at `ba638b4` on 2026-12-23. **All three original cases passed.** I found no additional critical bug in the checks below. I recommend clarifying the scope of Ctrl-Z and shortening the README.

The [previous review](https://github.com/r4d01/masen/blob/0762e5370c2a7796d1be66c6807741d9aa4a0a29/docs/FEEDBACK.md) covered `b947a4f`. The feature `redirected-stdin` addressed its three findings.

## Verification

| Case | Result on `ba638b4` |
| --- | --- |
| Ctrl-Z with redirected input | I created `go` only after Bash reported the stopped job. With a pipe, a file or `/dev/null`, the command waited for `fg` before writing `result`. |
| Read-only terminal input | The prompt appeared, the answer reached the program and the full 64 KiB arrived. The [fallback test](../internal/term/term_integration_test.go#L679) confirmed that masen drains and discards output if it cannot reopen the correct terminal. |
| Noninteractive resume | Sending `SIGCONT` to masen resumed the program. It printed `resumed` and exited 42. With `SIGTERM` followed by `SIGCONT`, it exited 143 without printing `resumed`. |

Formatting, vet, unit tests, integration tests and static Linux builds for amd64 and arm64 passed. All 137 top-level end-to-end tests passed. The suite skipped two ownership subtests because the account cannot change ownership. The background helper ran through its parent test. Selected terminal and signal tests passed 20 runs each.

I used Linux arm64, Go 1.27.5 and bubblewrap 0.12.0. I did not run the race detector or `govulncheck`.

I also checked four ways a run or an edit could affect host files.

| Case | Result |
| --- | --- |
| Read-only and overlay mounts | With `--mount .:ro`, the test program could not write to the test files, including `.git/config`. File and directory overlays kept the originals intact. |
| Nested writable mount | With `output: rw` under `.:ro` or `.:overlay`, changes to `output/log` persisted on the host. The preview and run summary both showed the exception. |
| Occupied host port | The preview succeeded, as [documented](../manual/usage.md#L116). The run exited 125 before the command created its file. The same command succeeded after I released the port. |
| Concurrent changes | In each of 25 pairs of simultaneous imports, one saved and the other kept its draft. I also changed the project file while `--edit` was open. masen kept both versions. |

## Clarify which processes Ctrl-Z stops

[The manual](../manual/exit-codes.md#L73) says the program cannot change files while the job is stopped. [Sandbox init](../internal/sandboxinit/sandboxinit.go#L202) sends signals to the program's process group. A worker in a different group can keep writing. I saw the same behavior in plain Bash.

To reproduce, use an empty test directory in interactive Bash. Save this worker as `task.sh`.

```sh
echo READY
while [ ! -e go ]; do sleep 0.05; done
echo ran > result
```

Run `masen sh -c 'timeout 12 sh ./task.sh; echo done' </dev/null`. After `READY`, press Ctrl-Z. At the prompt, run `touch go` and check for `result` before `fg`. Use a fresh directory for each case.

| Worker command inside the parent shell | When did the worker write `result`? |
| --- | --- |
| `sh ./task.sh` | After `fg` |
| `timeout 12 sh ./task.sh` | While Bash showed `Stopped` |
| `timeout --foreground 12 sh ./task.sh` | After `fg` |

Keep the current process-group behavior. Replace the broad statement in the manual with the following text. Use the same scope in [the description of `fg`](../manual/exit-codes.md#L63) and [the comment on suspendRedirected](../internal/hostrun/suspend.go#L205).

> With redirected input, masen sends a stop signal to the program's process group before it stops itself. Workers in other process groups can continue to change files while the shell shows the job as stopped.

## Optional simplifications

[IDEAS.md](IDEAS.md#L21) lists four deferred changes covering flag parsing, environment handling, mount indexing and validation after save. The previous response declined the extra case for entrypoints without profiles. It saved about 1.4 ms for 20 entrypoints. None of the five changes is in this merge.

## Suggested README

Replace [README.md](../README.md) with the text in the block below. Its links start at the repository root. This cuts the file from 1,355 to 353 words, including commands.

- Start with one read-only run. Show how to check the mount mode before each command.
- Drop the feature list and duplicate build instructions. Link to the manual for details and recipes.
- Keep the name story to one line. Remove the [claim that masen prevents harm to the host](../README.md#L142). A program can change files and Git hooks in the working directory by default.

Keep the [CLI warning](../internal/summary/warning.go#L7) and [minimal template](../templates/minimal.yaml.tmpl) verbatim. The [README test](../internal/hostrun/minimal_template_test.go#L35) checks the template.

I tested the draft in a temporary copy. Its shell commands passed with a local build and a noninteractive editor. I checked the local links and ran the documentation tests. To repeat the tests after replacing the README, run the following command.

```sh
go test -count=1 -run 'TestReadmeShowsMinimalTemplate|TestManualYAMLExamplesParse|TestMinimalTemplateImports' ./internal/hostrun
```

````markdown
# masen

Run scripts, build tools and AI agents in a Linux sandbox with [bubblewrap](https://github.com/containers/bubblewrap). The network proxy allows no hosts by default.

> **DO NOT MOUNT SENSITIVE DATA YOU DON'T WANT TO SHARE WITH THE AGENT. DO NOT MOUNT DIRECTORIES WITH LINKS TO SENSITIVE DATA.**

**The working directory is writable by default, including `.git`.** Back up your work first. Review changes before you run anything on the host. Programs can send data from read-only mounts to any host you allow. See the [threat model](manual/threat-model.md).

## First run

[Install masen](manual/install.md) with Go 1.27.5 or newer. Linux must allow unprivileged user namespaces. Keep a non-setuid `bwrap` on your `PATH`.

Try a new directory. No project file is necessary.

```sh
export PATH="$HOME/.local/bin:$PATH"
cd "$(mktemp -d "$HOME/masen-demo.XXXXXX")"
masen --inspect --mount .:ro
```

`--inspect` previews access without starting a program. Look for `Working directory ro` (read-only). The next command prints the summary and runs immediately.

```sh
masen --mount .:ro ls -a
```

Put masen options before the program. `--mount` applies to one run. A nested `rw` mount stays writable under a read-only parent.

## Save a command

The [minimal template](templates/minimal.yaml.tmpl) defines one named command (an entrypoint).

```yaml
# This is a minimal masen project file. It has one entrypoint, no extra mounts, no network and no credentials.
entrypoints:
  - name: hello
    command: [echo, hello]
    description: Print a greeting
```

Stay in the demo directory. Import the template from the checkout in the installation guide.

```sh
masen --import ~/opt/masen-src/templates/minimal.yaml.tmpl
```

Review the template. Close the editor without changes. In `vi`, type `:q` and press Enter. Answer `y` to create this directory's project file.

```sh
masen --inspect --entrypoint hello
masen --entrypoint hello
```

The preview now shows `Working directory rw` (writable). The command prints `hello`. Use `masen --edit` to change the project file. With one entrypoint, `masen` runs it. With several, `masen` shows a menu.

## Manual

- [Usage](manual/usage.md) · [Examples](manual/recipes.md) · [Exit codes and signals](manual/exit-codes.md)
- [Project files and profiles](manual/profiles.md) · [Import and edit](manual/import-edit.md) · [Entrypoints](manual/entrypoints.md)
- [Mounts](manual/mounts.md) · [Network](manual/network.md) · [Ports](manual/ports.md)

The name comes from Bill Masen in John Wyndham's *The Day of the Triffids*. [MIT license](LICENSE).
````
