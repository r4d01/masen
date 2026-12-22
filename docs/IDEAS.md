# Ideas

- Credential injection by the proxy: secrets stored on the host, bound to hosts by one rule list shared with the allowlist.
- Claude Code with a long-lived `claude setup-token` token swapped in by the proxy, so no credentials are mounted.
- `~/.claude` support through nested modes and `hide` (e.g. settings and hooks `ro`, `.credentials.json` hidden, `projects` `rw`).
- Codex support: unverified whether it has a long-lived token and accepts a plain-`http://` base URL.
- GitHub/git token injection: rewrite SSH remotes to `http://` via `GIT_CONFIG_*` for hosts with an injection rule.
- Refuse to start when the project's `.git/config`, `.git-credentials` or `credential.helper=store` holds a token.
- `.git` protection: `.git/hooks/`, `.git/config` and submodule hooks read-only inside the sandbox.
- Filter dangerous terminal escape sequences (e.g. OSC 52) from the program's output.
- Warn about symlinks leading outside the mounted directories (hardlinks need a costly scan).
- Traffic logging and TLS interception with a sandbox-only CA (v2).
- More starter templates: Arduino (GUI, serial devices that re-enumerate), Android (Gradle, `adb`), SSH keys (`known_hosts` and one key `ro`, only `host:22`).
- Open: pip, npm, go, Node `fetch`, `gh`, Claude Code and Codex are unverified through the proxy (curl, git over HTTPS and ssh are tested).
- Open: the Claude Code and Codex recipes in `manual/recipes.md` stay marked unverified until the author has run each by hand.
- Share one `within` path helper between `hostrun` and `project` (identical copies); `project` could export it, but a path helper doesn't fit its API.
- Open: checks and mounts are not atomic; a second sandbox in the same project could swap a symlink in between.
- Open: Claude Code's session directory name can exceed the file-name limit for long paths (`ENAMETOOLONG`); `${masen.ClaudeCodeEscapedWorkingDirectoryPath}` doesn't shorten it.
- Open: `~/.claude.json`, `settings.json` and `.credentials.json` are single-file mounts, which break programs that save by renaming a temporary file over them.
- Copy all output of a stopped program before the shell prompt shows; on a busy computer, the last part can show only after `fg`.
