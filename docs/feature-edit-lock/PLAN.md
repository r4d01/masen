# Edit lock

## Why
Two `masen --edit` sessions for the same directory can both report a successful save, and one text is lost.
This happens if both sessions save at almost the same moment. If not, the second session finds the conflict only after the editing.
A second session is now refused before its editor starts.

## Design
- **The lock:** `--edit` takes an exclusive, non-blocking `flock` on the project file itself, before it reads the text. It keeps the file open until the session ends, also while the text is saved. There is no separate lock file.
- **Release:** the kernel releases the lock when masen closes the file or ends, also after `kill -9`. The descriptor has `O_CLOEXEC`, so the editor does not get it. An editor that continues after `kill -9` changes only its own copy, which masen never saves.
- **Structure:** `readChecked` becomes two steps, and stays for its current callers. `openChecked` does all file checks and is the only function that opens a project file. `readOpened` reads the open file with the size limit. A new function `LockForEdit` opens, locks and reads. `Original` keeps the locked file, and `Unlock` closes it.
- **Replaced file:** a save can replace the file between the open and the lock of a second session. After the lock, masen compares the path with the open file. If they differ, it refuses with the current message "the project file changed while being checked". The editor does not start.
- **Busy:** masen exits 125 and does not start the editor. The message is also correct for a session that Ctrl-Z stopped, because that session keeps the lock:
  `masen: PATH: the project file is locked, probably by another masen --edit. Fix: finish that session; if it is stopped, resume it with fg`
- **Lock not possible:** `--edit` refuses, because it cannot protect the text. This is the case on NFS, where `flock` needs a file that is open for writing:
  `masen: PATH: cannot lock the project file: CAUSE. Fix: change the project file directly with your editor`
- **No lock:** runs, `--inspect`, `--import` and the directory source of `--import` do not lock and do not look at the lock.
- **Conflict check:** it stays as it is, for changes by other programs.

## Out of scope
- Changes by other programs in the short time between the comparison and the rename: they do not know the lock.
- Two parallel imports: the second one gets a conflict after the editing, and masen keeps its text.
- A sandboxed program that locks a project file mounted `ro`: it can block `--edit` while it runs. The manual states this limit.

## Tasks

### 01-lock-project-file
- **Status:** to do
- **Goal:** A second `masen --edit` for the same directory is refused before its editor starts, and no saved text is lost.
- **Touches:** `internal/project/load.go`, `internal/project/edit.go`, `internal/project/edit_test.go`, `internal/hostrun/edit.go`, `internal/hostrun/edit_integration_test.go`, `e2e/edit_test.go`, `manual/import-edit.md` (*Editing a project file*, *Conflict window*, *Exit codes*), `manual/threat-model.md` (*The configuration, if you mount it*)
- **Depends on:** none
- **Architecture:** Components (`internal/project`, `internal/hostrun`), Rules, Test commands, Decisions (editor on a private copy)
- **Done when:**
  - End-to-end tests: a second `--edit` exits 125 with the message, and its editor does not start. `--edit` works again after a save, a cancel, `SIGTERM` and `kill -9`, also if the editor still runs after `kill -9`. A session that Ctrl-Z stopped keeps the lock, and `fg` completes it. A run and an import from the locked directory work.
  - Unit tests: a file that is replaced between the open and the lock is refused. A lock error other than "busy" gives its message. The current tests for file checks and conflicts pass without changes.
  - A test checks that the manual quotes both new messages.
- **Changelog:** `masen --edit` now refuses to start if another `masen --edit` has the project file of the directory open. Before, two sessions that saved at the same moment could both report success, and one text was lost.
