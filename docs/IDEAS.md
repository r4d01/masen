# Ideas

Detailed reasoning behind *Later versions* in `docs/VISION.md`, plus detail moved out of the vision so it is not lost. Nothing here is a v1 commitment; `docs/VISION.md` decides scope.

## Later versions

### Credential injection by the proxy (rules)
A network rule matches host and optionally path and can set or replace headers with a named secret. Allowlist and injection are one rule list, so a secret goes only where a request is allowed. Paths are normalized before matching (`../`, `%2e%2e`). Secret values never live in a profile; they come from host-side storage (e.g. `~/.config/masen/secrets`), where each secret lists the hosts it may be sent to, and the proxy refuses any other host whatever the config says. The summary printed on every run shows secret-to-host rules prominently. Injection works only on plain `http://` requests; clients use real host names over plain `http://` (e.g. `ANTHROPIC_BASE_URL=http://api.anthropic.com`).

### Claude Code support
The user runs `claude setup-token` once on the host (a long-lived, about one-year OAuth token for Pro/Max/Team/Enterprise). Inside: a dummy `CLAUDE_CODE_OAUTH_TOKEN` and `ANTHROPIC_BASE_URL` pointing to the proxy; `ANTHROPIC_API_KEY` and `ANTHROPIC_AUTH_TOKEN` never set. The proxy swaps the bearer token, removes `x-api-key`, leaves `anthropic-beta` untouched, allows only known paths (initially `/v1/`, `/api/`) and answers 403 otherwise; streaming without buffering. Onboarding is marked done in the fresh home's `.claude.json`. No token refresh needed.

Caveats: inference-only token (Remote Control, `/feedback`, possibly the model picker may differ); anything in the sandbox can use the subscription through the proxy; usage must stay within the subscription terms.

### `~/.claude` support (nested modes and `hide`)
E.g. `~/.claude:rw` with `settings.json`, hooks, plugins, agents, commands, skills and `CLAUDE.md` as `ro`, `.credentials.json` hidden, and `~/.claude/projects` `rw` (sessions persist) or `overlay`.

Caveats: the `ro` overrides are a blocklist inside an `rw` folder and can miss new hook locations; `~/.claude/projects` exposes other projects' transcripts; `~/.claude.json` holds user-level MCP servers and other projects' paths and needs its own entry. MCP secrets in an allowed config are visible by the user's choice.

### Codex support
Unverified: whether a long-lived token exists, whether its endpoints can be pointed at a plain-`http://` base URL, how it accepts a placeholder login. Otherwise the proxy would have to refresh ChatGPT tokens without breaking the host login.

### Agent templates and `masen init`
Profiles act only as templates: `masen init <name>...` writes their lines (environment, home folder files, mounts with `hide` lines for credential files, network rules) into a profile, which stays the only source. Several templates combine in one config; upgrading masen never changes an existing config.

### `.git/config` token check
Refuse to start if the project's `.git/config` contains a token (e.g. in a remote URL), also covering `.git-credentials` or `credential.helper=store` inside the project. Comes with token injection.

### GitHub/git token injection
Rewrite SSH remotes to plain `http://` through git's environment configuration (`GIT_CONFIG_COUNT`/`GIT_CONFIG_KEY_n`/`GIT_CONFIG_VALUE_n`) for hosts with an injection rule. Generated per-project deploy keys are a further option.

### Port exposure
Expose services inside the sandbox to the host. pasta is a candidate; architect's call.

### Traffic logging and TLS interception (v2)
A sandbox-only CA, token injection into HTTPS and full-content logging, for analysing agent behaviour.

### Link checks
Warn about symlinks leading outside the mounted folders; hardlink detection needs a costly scan. Deferred because, without refused paths, there is no definition of a "sensitive" link target; the warning tells the user not to mount folders with links to sensitive data.

### `.git` protection
`.git/hooks/`, `.git/config` and submodule hooks read-only inside the sandbox. In v1 the current folder, including `.git`, is fully writable and the user reviews the agent's changes.

## Notes for the architect (moved from the vision)
Suggestions recorded during brainstorming. They belong in `docs/ARCHITECTURE.md` if the architect adopts them.

- **Relay:** the proxy listens on a Unix socket on the host, mounted into the sandbox. The sandbox has only loopback, so the masen binary itself (mounted read-only) runs as the sandbox's first process: it starts a relay on the sandbox's loopback (`127.0.0.1:8080`) that forwards each connection to the Unix socket, then runs the real program, forwarding signals and its exit code.
- **Proxy variables:** `HTTP_PROXY`, `HTTPS_PROXY` and `NO_PROXY` point to the relay.
- **Host header (now also a product-level rule):** for plain `http://` the proxy refuses requests whose `Host` header names a different host than the one it checked and connects to. Reason: on shared hosting and CDNs the server picks the site by `Host`, so without the check a request could reach another tenant, and later credential injection on plain HTTP would send tokens there.
- **Profiles:** named files under `~/.config/masen/`, selected with an option (e.g. `--profile NAME`); the default profile's name is a hash of the current folder's absolute path. Hash/encoding and option name are the architect's call. Nothing of a profile is mounted into the sandbox.
- **`--dry-run`:** prints the bubblewrap command and exits.
- **SSH route:** e.g. `ProxyCommand masen __connect %h %p`, set via `GIT_SSH_COMMAND` or a generated ssh config.
- **Config format:** illustrative only:
  ```
  mount ~/src/shared-lib       ro
  mount ~/.cache/go-build      overlay
  mount ~/notes                rw
  mount .env                   hide
  allow proxy.golang.org
  allow registry.npmjs.org
  tunnel github.com:22
  env   GOFLAGS
  ```

## Background on v1 decisions
Minor rationale removed from the vision because the outcome is stated there.

- **Mode name `overlay` instead of `tmpfs`:** describes what the mode does (a writable layer over the host copy) rather than where changes are stored.
- **Every missing path is an error:** chosen for simplicity over skipping missing nested paths with a note or warning.
- **Fresh home every run, no `.masen/space/`:** chosen over a persistent per-project home in the project, to keep v1 simple.
- **Empty environment instead of a secret-name filter:** host variables are passed only when named, so no filter is needed; secret-looking names are highlighted in the summary instead.
- **Kept in v1 because a working minimal sandbox needs them or they are cheap:** read-only system folders with hidden `/etc` files, private `/tmp`, fresh in-memory home, empty environment with named variables, the relay as first process, profiles, the warning and the summary on every run, the proxy's refusal of internal addresses and its host matching, `--dry-run`.
