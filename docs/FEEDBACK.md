# masen review and change plan

Review of `89f9bac` · 2026-12-21 · Compared with the first review of `db9765f` (`git show 130cf7e:docs/FEEFBACK.md`).

**Fix draft recovery first.** A failed save can discard a finished edit. The quick start and everyday launches work well. Recovery and scripting need the most attention. The main remaining simplification is to stop parsing the same profile several times per run.

The code examples below are proposals. Source line numbers refer to the reviewed revision. Update examples, manual quotes and message assertions in the same patch as any change to user-visible behavior.

## Who decides what

| Section | Kind | Route to |
|---|---|---|
| A, B, C, D, F | Bug fixes, error messages, documentation, cleanup within current behavior | Planner |
| E | Internal refactoring, E2 is a design sketch | Planner, with the architect if component boundaries change |
| G1–G3 | Visible changes to the summary, menu and help output | Product manager to confirm, then planner |
| G4 | New `--inspect` option, optional | Product manager decides |

Keep the current policy of **saving invalid text and reporting exit 125**. This follows the project's [architecture](ARCHITECTURE.md) and tests. Launch refuses the profile until repaired, and `--edit` can repair it. Missing tools and mount sources can still be resolved later.

## Usability at this revision

| Workflow | Assessment | What a user experiences |
|---|---|---|
| First run | Good | The README went from 683 to 138 lines. Both smoke tests work without a profile. The minimal template runs without agent credentials. |
| Daily use | Good | Named launches, menu controls, available names on mistakes and the selected name in the summary make the next step clear. See B for one hang. |
| Editing and recovery | Mixed | Invalid text can be repaired with `--edit`. A failed disk write can discard the user's only complete draft. |
| Scripts | Mixed | Stdout stays clean for piped commands. Exit 125 has several meanings and the promised error prefix can appear mid-line. |

These are judgments from code review and hands-on CLI checks. There was no user study.

## What changed since the first review

| Original task | Result at this revision |
|---|---|
| 1. Terminal | Fixed the original split-arrow and terminal restoration cases. Added a footer, size checks and signal tests. |
| 2. Save checks | Project-relative duplicates and profile-folder overlap are detected. Import refuses an overlapping project before reading the template. The save policy changed intentionally, as described above. |
| 3. Commands and ports | Rechecked empty executables, NUL, malformed brackets and `::3000`. All report errors. An empty later argument still works. |
| 4. First use | Minimal and advanced templates are separate. Missing profiles, empty lists and unknown names get distinct guidance. Mount hints identify the source. |
| 5. Rule ownership | `spec` owns the value rules. The two old allowlist disagreements, `a..b` and `a:080`, are rejected consistently. See E for repeated calls. |
| 6. Dead code | All five targets addressed, including the test-only filesystem, provenance and unused wrapper. |
| 7. Bookkeeping | Simpler flags, grouped mount metadata, distinct writable sources and deferred relay cleanup are in place. |
| 8. Saving | Checked reads are shared. Writing, publishing and syncing are separate. A sync failure reports that the profile is in place. See A. |
| 9. Documentation | Short README, 11 manual pages and tests of YAML examples. See D for instructions that still fail in practice. |
| 10. Tests and comments | Original stale comments, developer-home dependency, fixed test ports, descriptor cleanup and build defaults addressed. See F for smaller follow-ups. |

## Suggested order

| Start here | What to change | Expected result |
|---|---|---|
| [A](#a-protect-the-draft-if-a-save-fails) | Save cleanup | A failed write leaves a complete recovery copy |
| [B](#b-end-the-menu-even-when-a-launcher-ignored-the-signal) | Menu signals | No indefinite wait after restoring the terminal |
| [G](#g-usability-in-everyday-work) | Usability | Visible folder permissions, distinct menu choices and shorter errors |
| [C](#c-give-the-same-actionable-error-on-save-and-launch) | Diagnostics | The first error identifies the same file on save and launch |
| [D](#d-make-the-manual-examples-work-as-written) | README and manual | Commands work together and exit codes describe the result |
| [E](#e-reduce-repeated-profile-validation) | Profile preparation | One mount representation and fewer repeated checks |
| [F](#f-remove-obsolete-control-flow-comments-and-test-waits) | Editor, tests and hints | Simpler control flow and predictable cleanup |

## A. Protect the draft if a save fails

**Reproduced.** A directory without write permission made `--edit` discard the new text. In a separate test, a 256-byte write limit left a partial hidden file alongside the unchanged 84-byte profile. The complete 728-byte draft disappeared. The config directory needs cleanup while the private editing directory needs to survive.

### A1. Remove the incomplete file in the config directory

In [writeTemp](../internal/profile/edit.go#L141), returning an empty name resets the named result before deferred cleanup runs. Use the open file's stable name. Keep the named `err` result so the defer sees write, chmod, sync and close failures.

```diff
 if err != nil {
     f.Close()
-    os.Remove(name)
+    os.Remove(f.Name())
 }
```

**Test** a write failure after creation. In a child process only, ignore `SIGXFSZ`, set `RLIMIT_FSIZE` to 256 bytes and call `writeTemp` with 728 bytes in an empty test directory. Expect an error and an empty directory. [TestSaveFailureLeavesNothing](../internal/profile/edit_test.go#L414) currently stops at creation.

### A2. Keep the private editing copy

In [session.save](../internal/hostrun/session.go#L210), change only the default branch. The second return value controls whether [edit](../internal/hostrun/session.go#L102) deletes the private directory. Keep the special cases for conflicts and `SyncError`. The latter means the new profile is already in place.

```go
default:
    return failf(s.env.stderr, "%s; not saved, your text is in %s",
        summary.Escape(err.Error()), summary.Escape(copyPath)), true
```

**Example regression test** for [edit_integration_test.go](../internal/hostrun/edit_integration_test.go#L174), using the existing fixture.

```go
func TestEditSaveErrorKeepsDraft(t *testing.T) {
    f := newProfileFixture(t)
    f.use(f.editor(`printf 'allow: [new.example]\n' > "$f"`))
    f.save = func(string, profile.Original, []byte) error {
        return errors.New("disk full")
    }
    code, msg := f.simple("")
    wantCode(t, code, 125, msg)
    f.wantOld()
    dirs := f.tmpEntries()
    if len(dirs) != 1 {
        t.Fatalf("expected one recovery folder, got %v", dirs)
    }
    path := filepath.Join(f.tmp, dirs[0], filepath.Base(f.profilePath))
    wantIn(t, msg, "disk full; not saved, your text is in "+path)
    data, err := os.ReadFile(path)
    if err != nil || string(data) != "allow: [new.example]\n" {
        t.Fatalf("draft = %q, read error = %v", data, err)
    }
}
```

Repeat with `newImportFixture(t, importTemplate)`. Replace `f.wantOld()` with a check that `os.Stat(f.profilePath)` returns `os.ErrNotExist` via `errors.Is`. Avoid `f.wantNoProfile()` here because it also requires an empty temporary directory.

**Replace the blanket cleanup promise** in [import-edit.md](../manual/import-edit.md#L124), including the earlier “never lost” claim.

> If the save fails before the new profile is in place, masen keeps your draft in a private folder and prints its path. Copy the draft somewhere permanent before retrying. Remove the temporary folder once you have recovered your changes.
>
> If masen reports that the profile was saved but may not survive a crash, the new text is already in the profile. There is no separate recovery copy.

```text
masen: disk full; not saved, your text is in /tmp/masen-edit-123/project-example.yaml
```

## B. End the menu even when a launcher ignored the signal

**Reproduced.** Start masen with two entrypoints on a pseudo-terminal, inheriting ignored `SIGHUP` or `SIGINT`. Send that signal after the footer appears. The terminal is restored but [endBySignal](../internal/hostrun/hostrun.go#L77) can wait forever because resetting the handler can restore the ignored disposition.

Replace the unbounded wait. Add `time` to the imports. The caller already returns `128+N` if this function returns. One second is an example upper bound for delivery. A normally terminating signal ends the process immediately.

```go
func endBySignal(sig os.Signal) {
    s, ok := sig.(syscall.Signal)
    if !ok || s == syscall.SIGQUIT {
        return
    }
    signal.Reset(s)
    if signal.Ignored(s) || syscall.Kill(os.Getpid(), s) != nil {
        return
    }
    // Let the parent observe signal termination if delivery succeeds.
    time.Sleep(time.Second)
}
```

**Extend [TestMenuSignalEndsMasenBySignal](../e2e/entrypoint_test.go#L47).** In the two new cases use `name` equal to `"HUP"` or `"INT"`. Install the ignore disposition in the child so the test runner stays unaffected.

```go
cmd := exec.Command("sh", "-c", `trap '' "$1"; exec "$2"`, "sh", name, masenBin)
```

Wait for the footer and send the signal to the process as the existing test does. Require exit within three seconds and identical terminal settings. For inherited ignore, accept termination by that signal or the matching fallback code. Keep the existing stricter assertions for default dispositions.

**Suggested wording** for [entrypoints.md](../manual/entrypoints.md#L62) and [exit-codes.md](../manual/exit-codes.md#L25).

> When masen receives SIGINT, SIGTERM or SIGHUP in the menu, it clears the menu, restores the terminal and normally ends by that signal. If a launcher ignored the signal and it cannot terminate masen, the exit code is 128 plus the signal number. SIGQUIT also restores the terminal and gives 131. Typing Ctrl-C in the menu cancels the selection with exit 125.

## C. Give the same actionable error on save and launch

### C1. Name the profile once

Saving `ports: ["::3000"]` reports a path. Running `masen true` then omits it. [Load](../internal/profile/load.go#L46) already adds the path for decoding errors. Change only the later [checkProfile failure](../internal/hostrun/hostrun.go#L134). An absent profile can still have a project overlap error, so check `Found`. Leave CLI and combined profile/CLI errors alone.

```go
if err := checkProfile(res.Profile, home, cwd); err != nil {
    if res.Found {
        return fail(fmt.Errorf("%s: %w", res.Path, err))
    }
    return fail(err)
}
```

### C2. Show the first YAML issue

Two unknown fields currently produce one line with literal `\x0a` separators and a Go type name. In [decode](../internal/profile/load.go#L217), keep strict decoding. Handle the first `yaml.TypeError` entry before the usual terminal escaping. Add `strings` to the imports. The special wording below depends on the pinned decoder's message format, so keep the fallback and test it.

```go
if err := dec.Decode(&p); err != nil && !errors.Is(err, io.EOF) {
    var issues *yaml.TypeError
    if errors.As(err, &issues) && len(issues.Errors) > 0 {
        first := issues.Errors[0]
        if head, ok := strings.CutSuffix(first, " not found in type profile.Profile"); ok {
            if line, field, ok := strings.Cut(head, ": field "); ok {
                return Profile{}, fmt.Errorf("%s: unknown profile field %q", line, field)
            }
        }
        return Profile{}, errors.New(first)
    }
    return Profile{}, err
}
```

**Example for [import-edit.md](../manual/import-edit.md#L100)** after editing an existing file with `bogus: 1` on line 1. Use the same message in [TestEditSyncErrorAndInvalidText](../internal/hostrun/edit_integration_test.go#L750). Keep its separate sync warning.

```text
masen: /home/you/.config/masen/project-example.yaml: line 1: unknown profile field "bogus"; saved
```

### C3. Keep the prompt separate from diagnostics

With piped answers, stderr currently contains `[y/N] masen: ...`. In [askLine](../internal/hostrun/session.go#L64), immediately after printing the prompt, add the following using `golang.org/x/term`. Keep interactive typing on the prompt line.

```go
if !term.IsTerminal(int(s.env.stdin.Fd())) || !term.IsTerminal(int(s.env.stderr.Fd())) {
    defer fmt.Fprintln(s.env.stderr)
}
```

**Replace the scripting advice** in [exit-codes.md](../manual/exit-codes.md#L19).

> A program can exit 125 and can print a line beginning with `masen:`. The prefix helps a person read stderr. A script cannot use either the prefix or the exit code to identify the source of the failure with certainty.

**Check all three changes** with an unchanged import and piped `y`, `n` and EOF. For `y`, try two unknown fields and separately a reserved `HOME` entry. Require one diagnostic starting on its own line. Compare it with the next launch using `strings.TrimSuffix(savedLine, "; saved") == runLine` after removing line endings. Repair through `--edit` and expect `masen true` to work. A malformed CLI `--port` must still name the CLI error without a profile path.

## D. Make the manual examples work as written

### D1. Combine ports without a collision

[ports.md](../manual/ports.md#L3) currently claims host port 3000 in both examples. Replace the opening example and the uniqueness rule together.

> If the server listens on port 3000 in the sandbox, add this mapping to the profile to reach it on host port 8080.

```yaml
ports:
  - "8080:3000"
```

> To expose it on host port 3000 as well for one run, use the following command.

```sh
masen --port 3000 npm run dev
```

> With both ports free, either `http://127.0.0.1:8080` or `http://127.0.0.1:3000` reaches the same server. Each host port number can appear only once across the profile and command line, even with different bind addresses.

**Check** in [ports_test.go](../internal/spec/ports_test.go). No listener or installed npm is needed.

```go
func TestManualPortCombination(t *testing.T) {
    ports, err := parsePorts([]string{"8080:3000"}, []string{"3000"})
    if err != nil || len(ports) != 2 ||
        ports[0].HostPort != 8080 || ports[1].HostPort != 3000 ||
        ports[0].SandboxPort != 3000 || ports[1].SandboxPort != 3000 {
        t.Fatalf("ports = %+v, error = %v", ports, err)
    }
}
```

### D2. Give edit and import one outcome table

After A, put the table below in [import-edit.md](../manual/import-edit.md#L136). In [exit-codes.md](../manual/exit-codes.md#L11), retain the run errors under 125. Replace the editing clauses there and the “0 after a save” paragraph with this sentence and link.

> `--edit` and `--import` can return 125 even after writing the profile. See [editing outcomes](../manual/import-edit.md#exit-codes) to find your text.

| Outcome | Exit | Where is the text? |
|---|---:|---|
| Saved and checks passed | 0 | In the profile |
| Unchanged edit | 0 | Original profile, even if invalid |
| Declined unchanged import or EOF at the prompt | 0 | No profile created |
| Saved and checks failed | 125 | In the profile. Reopen with `masen --edit` |
| Directory sync failed | 125 | New profile visible. A crash may lose the update |
| Conflict, oversized edit or failed write before publication | 125 | Draft at the printed path. Existing profile left alone |
| Editor failed or setup refused | 125 | No profile change. No recovery copy promised |

**README replacement** for [the editing paragraph](../README.md#L100).

> `--edit` saves your changes even if the profile contains errors. A message ending in `; saved` means your text is in the profile. Run `masen --edit` again to fix it. See the [editing outcomes](../manual/import-edit.md#exit-codes) for other cases.

When copying the link, use `manual/import-edit.md#exit-codes` in the README and `import-edit.md#exit-codes` in the manual. Retain the existing profile location and visibility explanation.

### D3. Replace misleading statements

| Location | Suggested replacement |
|---|---|
| [README](../README.md#L70) | “This profile adds one command and grants no additional access. The project, including `.git`, is still writable by default.” |
| [mounts.md](../manual/mounts.md#L20) | “A program can change files in the project and other writable mounts. A normal run only reads the profile. Use `--import` to create it and `--edit` to change it.” |
| [install.md](../manual/install.md#L6) | “Directory overlays require bubblewrap 0.11.0 or newer and Linux 5.11 or newer. Regular file overlays use `--bind-data`.” |
| [install.md](../manual/install.md#L30) | “You can sandbox the masen checkout with an installed copy. Both the masen and bwrap executables must be outside the project and every writable host mount.” |
| [profiles.md](../manual/profiles.md#L11) | “After moving a project, import the template again in the new folder. If you reuse the old profile, update the header and review every expanded path, including the Claude session directory. Template variables expand only during import.” |

### D4. Make recipes portable

In [recipes.md](../manual/recipes.md#L63), replace the hardcoded session path in the Claude recipe and the hardcoded socket in the VS Code recipe. Put each line under its own recipe's existing `mounts` key.

```yaml
  ~/.claude/projects/${masen.ClaudeCodeEscapedWorkingDirectoryPath}: rw  # must already exist
```

```yaml
  /run/user/${masen.UserID}/${masen.WaylandDisplay}: ro
```

In [the starter instructions](../manual/recipes.md#L161), use “Import supports four variables. The starter uses the Claude directory name, user ID and Wayland display. Editing a saved profile leaves variable names literal.”

In [the import guide](../manual/import-edit.md#L7) and the starter instructions, make the two sources alternatives. Only the local command should execute if a user copies the whole block.

```sh
cd ~/src/myproject
masen --import ~/opt/masen-src/templates/starter.yaml.tmpl
# Alternatively, after reviewing the remote template, use this command instead
# masen --import https://raw.githubusercontent.com/r4d01/masen/main/templates/starter.yaml.tmpl
```

**Check** the examples with a different project path, UID 1234 and `WAYLAND_DISPLAY=wayland-1`. Expect `/run/user/1234/wayland-1` after expansion. Preserve the warnings about shared permissions and the current verification status of each tool.

## E. Reduce repeated profile validation

Production Go in `cmd` and `internal` grew by 139 lines including comments since the first review. [menu.go](../internal/menu/menu.go) accounts for 166 added lines net; the rest shrank by 27. Keep the terminal handling. Concentrate further simplification on how a profile becomes a launch configuration: a future rule change currently has to account for three parsing stages.

### E1. Remove the mount conversion first

[profile](../internal/profile/profile.go#L17) already imports `spec`. Keep `Mounts` as a named slice so it can still implement `UnmarshalYAML`. Delete the two-field `profile.Mount` struct. These are separate edits in the same file.

```diff
-type Mounts []Mount
+type Mounts []spec.MountEntry

-out = append(out, Mount{Path: k.Value, Mode: mode})
+out = append(out, spec.MountEntry{Path: k.Value, Mode: spec.Mode(mode)})

-mode, err := spec.ParseMode(m.Mode)
+mode, err := spec.ParseMode(string(m.Mode))

-p.Mounts[i].Mode = string(mode)
+p.Mounts[i].Mode = mode
```

Pass `p.Mounts` directly to `spec.ResolveMounts` in [checks.go](../internal/hostrun/checks.go#L81). Set `Profile: res.Profile.Mounts,` in [the input literal](../internal/hostrun/hostrun.go#L150). Remove the separate assignment, `specMounts` and [TestSpecMounts](../internal/hostrun/edit_test.go#L33). Use `spec.MountEntry` in the starter tests. In [TestLoadOK](../internal/profile/profile_test.go#L121) use keyed literals such as `Mounts{{Path: "~/go/pkg/mod", Mode: "ro"}}` for the external struct type.

### E2. Share checked values between save and launch

[Profile.validate](../internal/profile/profile.go#L69), [spec.Check](../internal/spec/check.go#L21) and [Build](../internal/spec/build.go#L137) each parse the allowlist. Mount destinations are expanded twice. Work in small steps and retain the current order of reported errors.

**Design sketch** for the boundary in `spec`. These are proposed types and calls. Implement the preparation step by moving the existing checks. Delete each superseded raw input as its callers migrate.

```go
type Prepared struct {
    Allow   AllowList
    Ports   []Port
    Mounts  []ResolvedMount
    EnvKeys []string
}
```

For example, take `raw.Allow` from the current `spec.Input` and return the parsed list that `spec.Check` currently discards.

```go
allow, err := parseAllowList(raw.Allow)
if err != nil {
    return Prepared{}, err
}
```

Use `Allow: allow` in the returned `Prepared`. Once all fields have migrated, replace the raw profile fields on the launch input with one field, `Profile Prepared`. Set `Allow: in.Profile.Allow` in the final `Spec`. Remove the earlier per-entry parse only once all callers that require value checks reach preparation. Move the invalid-allow cases with the rule, including the bare IPv6 tests. Keep strict YAML shape checks in `profile`.

For ports, [parsePorts](../internal/spec/ports.go#L134) currently starts with an empty map and parses both lists. A merge function can start with the checked profile ports, then run the existing parse and duplicate logic only for CLI entries. Preserve the raw entry text and origin of each port for error messages.

```go
out := slices.Clone(prepared.Ports)
first := make(map[uint16]Port, len(out))
for _, p := range out {
    first[p.HostPort] = p
}
```

| Stage | Example responsibility |
|---|---|
| Save and launch | Prepare the profile for the physical project. Run the initial overlap check with its writable destinations. On launch, finish these checks before opening the menu. |
| Launch only | Merge CLI entries with the prepared slices. Seed duplicate checks with the profile's destinations and host ports. Report both origins on a collision. |
| Final host checks | Resolve physical sources and links. Recheck overlap with actual writable sources, including CLI mounts. Check devices, executables and listeners. |

**Check** that `env: [HOME]` still wins over a duplicate mount in the same file. A missing tool must still allow saving. A duplicate introduced by `--mount` must identify both origins. Preserve the proxy's different HTTP and CONNECT defaults.

### E3. Check expanded paths in documentation tests

The [example helper](../internal/profile/starter_template_test.go#L47) currently stops after `spec.Check`. After E1, pass the same `folder` used by `ImportText` into `parseAndCheck`. Add this before returning `p`.

```go
if _, err := spec.ResolveMounts(p.Mounts, nil, testHome, folder); err != nil {
    t.Fatalf("resolve example mounts: %v", err)
}
```

Pass the loop folder in `TestStarterTemplateImports` and `starterFolders[0]` in the remaining starter calls, including [the commented ports block](../internal/profile/starter_template_test.go#L166). Use `"/home/you/src/myproject"` for the minimal and manual examples. When E2 lands, replace both checks with the shared preparation call. Test `mounts: {x: ro, ./x: rw}` and `mounts: {/proc: ro}` as refusals. Keep published recipes independent of installed programs.

## F. Remove obsolete control flow, comments and test waits

There are no further clear candidates for deleting entire production functions. Keep methods called through Go interfaces, including `editFlag.IsBoolFlag` and `SyncError.Unwrap`.

### F1. Reduce editor state and handle large imports explicitly

[The editor](../internal/hostrun/session.go#L82) runs once. Drop `flow`, `proceed` and `finish`. Change `runEditor` to return `int`, returning `0` on success and the existing failure code otherwise. Inline the single call to `readResult` into `edit`. Move the size check from `save` to immediately after `readCopy`. Keep the pending signal check at the start of `save`.

**Example tail of edit** after `writeCopy`. Reuse the existing `keep` variable and deferred cleanup.

```go
if code := s.runEditor(copyPath); code != 0 {
    return code
}
if sig, ok := s.pending(); ok {
    return s.abort(sig)
}
data, err := readCopy(copyPath)
if err != nil {
    return failf(s.env.stderr, "%s; %s not changed",
        summary.Escape(err.Error()), summary.Escape(s.orig.Path))
}
if err := profile.CheckSize(data); err != nil {
    keep = true
    return failf(s.env.stderr, "%s: %s; not saved, your text is in %s",
        summary.Escape(s.orig.Path), summary.Escape(err.Error()), summary.Escape(copyPath))
}
if bytes.Equal(data, initial) {
    accept := false
    if s.imported {
        line, sig := s.askLine("Imported profile has not been modified. Do you want to use it anyway? [y/N] ")
        if sig != nil {
            return s.abort(sig)
        }
        accept = yes(line)
    }
    if !accept {
        s.say("no changes, %s not saved", summary.Escape(s.orig.Path))
        return 0
    }
}
code, keep := s.save(data, copyPath)
return code
```

**Why the order matters.** A 1 MiB source can exceed the limit after import adds the header. The bounded read then differs from the original even with a no-op editor. The current CLI skips the prompt and keeps the full draft. Make that behavior explicit in [import-edit.md](../manual/import-edit.md#L106).

> The 1 MiB limit also applies to the expanded profile, including its header. If the edited copy is too large, masen skips the confirmation prompt, prints the draft path and exits 125. Shorten the draft before trying again.

**Check** unchanged edit, declined import, intentionally empty replacement, oversized expanded template and interrupted edit. Verify the recovery copy contains every byte beyond the read limit.

### F2. Replace stale comments

| Location | Suggested comment |
|---|---|
| [readCopy](../internal/hostrun/session.go#L308) | `// Read one extra byte so CheckSize can detect an oversized draft.` Keep the explanation about editors replacing files. |
| [readLine](../internal/hostrun/session.go#L324) | `// Read only the answer to the unchanged-import prompt.` |
| [checkProfile](../internal/hostrun/checks.go#L75) | `// Check the profile before launch or after a save. Overlap checks follow existing symlinks.` |
| [Profile](../internal/profile/profile.go#L26) | `// Profile holds decoded YAML. Port and reserved environment checks run separately.` |
| [term](../internal/term/relay.go#L8) | `// The caller handles signals and defers Stop after Start succeeds. Stop restores the terminal.` |
| [Save](../internal/profile/edit.go#L49) | `// Rename can overwrite a concurrent edit after the last comparison. For a new profile, Link detects a competing creation.` |

### F3. Stop leaving sleeping test writers behind

[runKeys](../internal/menu/menu_test.go#L36) keeps pipes open by sleeping for an hour. Pass a named end condition instead of `wake bool`. Use `sendEOF` for normal calls, `keepOpen` with zero gap for lone Esc and `sendWake` for the wake test.

```go
type inputEnd int

const (
    sendEOF inputEnd = iota
    keepOpen
    sendWake
)
```

**Replace the cleanup and writer** in `runKeys`, naming the new parameter `end inputEnd`. Only sleep between consecutive chunks. The test owns pipes that intentionally stay open.

```go
done := make(chan struct{})
t.Cleanup(func() {
    inR.Close()
    wakeR.Close()
    <-done
    if end != sendEOF {
        inW.Close()
    }
    wakeW.Close()
})
go func() {
    defer close(done)
    if end == sendEOF {
        defer inW.Close()
    }
    for i, chunk := range chunks {
        if i > 0 {
            time.Sleep(gap)
        }
        if _, err := inW.WriteString(chunk); err != nil {
            return
        }
    }
    if end == sendWake {
        wakeW.Write([]byte{1})
    }
}()
```

Add deterministic [parseKey](../internal/menu/menu.go#L168) cases alongside the timed pipe test. For `"\x1b["` expect `keyNone, 0`. For `"\x1b[B"` and `"\x1bOB"` expect `keyDown, 3`. Re-run `go test -count=20 ./internal/menu`.

### F4. Avoid a broken shell command in a mount hint

`masen --mount 'missing files/:ro' true` currently proposes an unquoted `mkdir -p` command that would create two paths. In [missingHint](../internal/spec/build.go#L252) keep the existing origin-specific ending and change the directory case.

```diff
-    create = "create it (mkdir -p " + e.Dest + ")"
+    create = "create the directory"
```

**Example for [mounts.md](../manual/mounts.md#L65) and [exit-codes.md](../manual/exit-codes.md#L45)** in place of `(mkdir -p DIR)`.

```text
masen: mount "missing files/": /home/you/project/missing files does not exist; create the directory, or fix or drop this --mount
```

Replace the old `missingHint` comment with `// Suggest a directory only when the original path ends in a slash.` Update [the hint tests](../internal/spec/build_test.go#L736) to assert `create the directory` for a trailing slash. Keep `create it` for paths without one.

## G. Usability in everyday work

The first run and named launches worked with real bubblewrap. Recovery and recognizing which permissions apply were harder. These are observations from CLI checks on `89f9bac` and pseudo-terminal sessions, without a user study. G1–G3 can ship independently. G4 is an optional product decision.

### G1. Make a change of folder obvious

**Highest priority for usability.** I imported a profile with `.: ro` and `.env: hide`. A named launch at the project root showed both rules. From `project/sub`, `masen true` used the defaults and showed `sub` as writable. A named launch there correctly refused the missing profile. This is the intended per-folder behavior. A user accustomed to Git finding the project root may expect the parent's settings to follow them.

The default summary occupied 17 lines, about 26 rows at 80 columns with my temporary paths. A small configured run with its one-line greeting took about 30 rows. The [profile notice](../internal/summary/summary.go#L46) appears near the top and the command starts immediately.

**Suggested change.** Keep the complete warning and detailed summary. Finish with one short line naming the physical folder, effective mode of the project mount and profile status. Include the selected entrypoint when present. Put the mode first so a long path cannot push it out of view. The two runs could end like this.

```text
Project ro  /home/you/project      profile loaded  entrypoint test
Project rw  /home/you/project/sub  no profile, defaults apply
```

Pass `cwd` as `ProjectDir` on [summary.Info](../internal/summary/summary.go#L14). During the existing mount loop, use `if !m.SelfBind && m.Dest == info.ProjectDir { projectMode = m.Mode }`. Escape the path and name as usual. This describes the project mount only. Keep nested exceptions such as `out: rw` visible in the details.

**Add beside the first run in the [README](../README.md#L50).**

> A profile applies only to the folder where you created it. If you enter a subfolder, masen uses that folder's own profile or the defaults. The default makes the current folder writable. To use the parent profile, launch from the parent folder.

**Check** a root and subfolder with separate and absent profiles, `.:ro`, `.:overlay`, a writable child under a read-only project, and `NO_COLOR=1`. The final line must work without color. Keep profile selection explicit and per folder.

### G2. Keep entrypoint choices distinguishable

**Reproduced at 32 columns.** The entries `deploy-catalog-service-europe-staging` and `deploy-catalog-service-europe-production` produced these [menu rows](../internal/menu/menu.go#L273). I cancelled without launching either.

```text
[x] deploy-catalog-service-euro
[ ] deploy-catalog-service-euro
↑/↓ move · Enter run · Esc
```

**Small fix.** Trim descriptions first. If a complete name cannot fit, use the existing [size refusal](../internal/menu/menu.go#L51) before entering raw mode. Print the available names and the command to run one. A 24-entry profile on a 24-row terminal currently suggests a name without listing any. Reuse [entrypointNames](../internal/hostrun/hostrun.go#L209) for the first ten. When more exist, explain how to see the rest.

```go
// In Choose, after obtaining the width and before changing terminal mode.
for _, item := range items {
    label := "[x] " + summary.Escape(item.Name)
    if cut(label, width) != label {
        return 0, ErrDoesNotFit
    }
}
```

In `chooseProgram`, handle `errors.Is(err, menu.ErrDoesNotFit)` before the general error. For [entrypoints.md](../manual/entrypoints.md#L56), show how to recover from a menu with 24 short names.

```text
masen: menu does not fit. Use --entrypoint NAME or enlarge the terminal.
Entrypoints: run01, run02, run03, run04, run05, run06, run07, run08, run09, run10, and 14 more
Open the profile with masen --edit to see all names.
```

Keep the first line as the error. When the names fit but the footer does not, use `↑/↓  Enter run  Esc cancel`. Test equal prefixes, a long description, the 24-entry case and normal selection at 80 columns. Never launch from an ambiguous menu.

### G3. Put a working example where people get stuck

**Reproduced.** Plain `masen` in a new project printed 21 lines, about 30 rows at 60 columns. A typo such as `--entrypont` also printed 21 lines. The specific error can scroll away. `masen --mount` says `flag needs an argument: -mount`. A different mistake, `masen echo --mount .:ro`, successfully printed `--mount .:ro` because everything after the program belongs to it.

**Suggested [help text](../internal/hostrun/flags.go#L14).** Keep the full option reference under `--help`. Put these examples before it, under “First run in a folder without a profile”.

```text
The current folder is writable by default, including .git.
Put masen options before the program. No profile is required.

  masen --mount .:ro ls    List the project with a read-only project mount
  masen true               Show access and run a command that does nothing
```

Replace the full help dump in [usageError](../internal/hostrun/flags.go#L216) with a short hint. Use the existing `missingValue` handling for `--mount` and `--port`. Keep `--help` on stdout, errors on stderr and exit 125 for missing input. [usage.md](../manual/usage.md#L1) could show each correction alongside its command.

```text
masen: no program or profile here. Try masen --mount .:ro ls or masen --help
masen: --mount needs a path. Try masen --mount .:ro ls
masen: --port needs a mapping such as --port 8080:3000
```

For an unknown option the generic code can return `failf(stderr, "%s. Try masen --help", summary.Escape(err.Error()))`. Import `internal/summary` for escaping. Update [the usage assertions](../internal/hostrun/hostrun_test.go#L123) to check the correction and absence of the full help text. Preserve [argument forwarding](../internal/hostrun/flags_test.go#L96). For a project with an existing profile, use `masen true` to see the configured mounts. A profile that already sets `.` cannot also take a CLI mount there.

### G4. Optional — preview access and list every entrypoint with one command

`masen true` is a useful smoke test. It takes the [normal launch path](../internal/hostrun/hostrun.go#L179), including opening configured host ports. With more than ten names, noninteractive errors only list the first ten. Consider a single `--inspect` option if previewing a profile and finding names are frequent tasks.

```text
$ masen --inspect
Project ro  /home/you/project  profile loaded
Entrypoints: build, test, review
Planned ports: 127.0.0.1:8080 -> sandbox 3000
No ports opened. No program started.
```

This is proposed output, shortened here. Reuse the normal profile checks, mount resolution and full summary. Skip the menu, `bwrap.Args`, `forward.Listen` and `run`. List names without command arguments or environment values. Label ports as planned because availability has not been tested. Preserve `masen true` for checking whether the sandbox actually starts.

**Check** two profiles, one with an occupied host port and 24 names, the other with a single entrypoint that would create a marker file. Inspection must leave the port alone, show all 24 names in the large profile, and never create the marker in the single-entrypoint case.

## Verification

### Baseline at `89f9bac`

Linux arm64, Go 1.27.5, bubblewrap 0.12.0. Formatting, all three vet modes, static Linux arm64 and amd64 builds, and the following tests passed.

```sh
go test -count=1 ./...
go test -count=1 -tags integration ./internal/...
go test -count=1 -tags e2e -v ./e2e/...
go test -count=20 ./internal/menu
```

The end-to-end suite ran with real bubblewrap. 66 top-level tests passed. Two `TestRefOwnership` subtests skipped because the account could not change file or folder ownership.

In temporary homes and projects the reviewer ran `masen true`, `masen --mount .:ro ls`, minimal import, plain and named `hello`, unchanged edit, repair of invalid text and a child returning 125. On a pseudo-terminal both split arrow encodings selected the second entry and normal signal handling restored the terminal. Race detection, vulnerability scanning, desktop sessions and third-party agent compatibility were outside this review.

### Proposed examples

The reviewer checked the proposed edits in A–F in a disposable copy of `89f9bac` on Linux arm64 with Go 1.27.5. The repository implementation is unchanged. E2 is a design sketch. For G, only the existing CLI was tested. The proposed changes in G have not been implemented.

- The four packages below passed with the integration tag. Vet passed for the same packages. The menu suite passed 20 consecutive runs.
- A forced partial write left the original intact, retained all 728 draft bytes and left no partial config file. The editor also saved an intentionally empty replacement and retained an oversized expanded import in full.
- On a pseudo-terminal, inherited ignored HUP and INT exited 129 and 130. Default HUP, INT and TERM ended by signal. QUIT exited 131. Each restored the terminal.
- Diagnostics were compared for a malformed port, unknown YAML fields and reserved `HOME`, along with the port combination, recipe expansion with a different UID and display, and rejection of duplicate and refused example paths.

```sh
go test -count=1 -tags integration ./internal/profile ./internal/spec ./internal/menu ./internal/hostrun
go vet -tags integration ./internal/profile ./internal/spec ./internal/menu ./internal/hostrun
go test -count=20 ./internal/menu
```

After implementation, also run the complete suites. The baseline above covers the unchanged revision. The example checks above do not cover a full end-to-end run or third-party applications.

```sh
go test -count=1 ./...
go test -count=1 -tags integration ./internal/...
go test -count=1 -tags e2e ./e2e/...
```
