package profile

import (
	"fmt"
	"slices"
	"strings"
)

// MountLine is one mounts entry of a starter.
type MountLine struct {
	Path, Mode, Comment string
	Adapt               bool // depends on the installation; Comment ends with "adapt"
	ClaudeFolder        bool // Path + the Claude project name of the current folder
}

// AllowLine is one allow entry of a starter.
type AllowLine struct{ Value, Comment string }

// EnvLine is one env entry of a starter. Commented entries are alternatives
// shown as comments.
type EnvLine struct {
	Value, Comment string
	Commented      bool
}

// Starter is a built-in starting profile, offered by --init (and --edit without a profile) for a new profile.
// It is copied into the editing text once and never read at run time.
type Starter struct {
	Name, Title string
	Verified    bool
	Notes       []string // comment lines at the start of its mounts block
	Mounts      []MountLine
	Allow       []AllowLine
	Env         []EnvLine
}

var starters = []Starter{
	{
		Name: "Claude", Title: "Claude Code",
		Notes: []string{
			"Claude's updater fails inside the sandbox; that is expected.",
			"The session folder also holds Claude's auto-memory, which later Claude sessions on the host load: what the agent writes there reaches them.",
		},
		Mounts: []MountLine{
			{Path: "~/.local/share/claude", Mode: "ro", Comment: "the installed program; adapt", Adapt: true},
			{Path: "~/.local/bin/claude", Mode: "ro", Comment: "its launcher; adapt", Adapt: true},
			{Path: "~/.claude/.credentials.json", Mode: "rw", Comment: "credentials; rw keeps refreshes, overlay loses them"},
			{Path: "~/.claude.json", Mode: "overlay", Comment: "stops the theme and trust prompts; overlay: holds mcpServers"},
			{Path: "~/.claude/settings.json", Mode: "overlay", Comment: "e.g. permissions.defaultMode; overlay: holds hooks"},
			{Path: "~/.claude/projects/", Mode: "rw", Comment: "this folder's sessions; must exist: mkdir -p it", ClaudeFolder: true},
		},
		Allow: []AllowLine{
			{"api.anthropic.com", "model requests"},
			{"platform.claude.com", "token exchange and refresh"},
			{"claude.ai", "account authentication"},
		},
		Env: []EnvLine{
			{"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC", "optional: turns off updater, telemetry and the like", false},
			{"CLAUDE_CODE_OAUTH_TOKEN", "instead of the credentials file (from `claude setup-token`)", true},
			{"ANTHROPIC_API_KEY", "or an API key, instead of the credentials file", true},
		},
	},
	{
		Name: "Codex", Title: "Codex CLI",
		Mounts: []MountLine{
			{Path: "~/.nvm/versions/node/v24.0.0", Mode: "ro", Comment: "the Node.js and the npm prefix that hold codex; adapt", Adapt: true},
			{Path: "~/.codex/auth.json", Mode: "rw", Comment: "credentials; rw keeps refreshes, overlay loses them"},
		},
		Allow: []AllowLine{
			{"api.openai.com", "API key login"},
			{"chatgpt.com", "model requests with a ChatGPT login"},
			{"auth.openai.com", "login, token refresh and revocation"},
		},
		Env: []EnvLine{
			{"OPENAI_API_KEY", "instead of the credentials file", true},
		},
	},
	{
		Name: "Git", Title: "git",
		Mounts: []MountLine{
			{Path: "~/.gitconfig", Mode: "ro", Comment: "your identity and settings; some setups use ~/.config/git/config; adapt", Adapt: true},
		},
		Allow: []AllowLine{
			{"github.com", "git over HTTPS"},
		},
	},
	{
		Name: "GitHub CLI", Title: "gh",
		Notes: []string{
			"hosts.yml in ~/.config/gh/ can hold your GitHub token in plain text;",
			"this mount makes it readable inside the sandbox (see GH_TOKEN below).",
		},
		Mounts: []MountLine{
			{Path: "~/.config/gh/", Mode: "ro", Comment: "gh's settings and login; may hold the token"},
		},
		Allow: []AllowLine{
			{"github.com", "git over HTTPS"},
			{"api.github.com", "the GitHub API"},
		},
		Env: []EnvLine{
			{"GH_TOKEN", "instead of mounting ~/.config/gh/", true},
		},
	},
}

// Starters returns the built-in starting profiles in menu order. The result is
// a copy.
func Starters() []Starter {
	out := make([]Starter, len(starters))
	for i, s := range starters {
		s.Notes = append([]string(nil), s.Notes...)
		s.Mounts = append([]MountLine(nil), s.Mounts...)
		s.Allow = append([]AllowLine(nil), s.Allow...)
		s.Env = append([]EnvLine(nil), s.Env...)
		out[i] = s
	}
	return out
}

// StarterText returns the first editor text for a new profile built from the
// picked starters (names, in menu order). picked must not be empty and must
// name existing starters; otherwise StarterText panics.
func StarterText(physicalCwd string, picked []string) []byte {
	if len(picked) == 0 {
		panic("profile.StarterText: no starter picked")
	}
	var sel []Starter
	for _, p := range picked {
		i := slices.IndexFunc(starters, func(s Starter) bool { return s.Name == p })
		if i < 0 {
			panic(fmt.Sprintf("profile.StarterText: unknown starter %q", p))
		}
		sel = append(sel, starters[i]) // render only reads it
	}
	return render(sel, physicalCwd)
}

const startersModes = `# Modes: hide (replaced by an empty file or folder), ro (read-only, the
# default), overlay (writable, changes discarded at exit),
# rw (changes reach the host), dev (device nodes only).
`

// entry is one rendered line: text is the YAML (or commented YAML) part.
type entry struct {
	text, comment string
	active        bool
}

// block is the entries of one starter under one key.
type block struct {
	title   string
	notes   []string
	entries []entry
}

func render(sel []Starter, physicalCwd string) []byte {
	var b strings.Builder
	b.WriteString(header(physicalCwd))
	b.WriteString("#\n")

	var names, unverified []string
	adapt := false
	for _, s := range sel {
		names = append(names, fmt.Sprintf("%s (%s)", s.Name, s.Title))
		if !s.Verified {
			unverified = append(unverified, s.Name)
		}
		for _, m := range s.Mounts {
			adapt = adapt || m.Adapt
		}
	}
	if len(sel) == 1 {
		b.WriteString("# Started from the built-in profile " + names[0] + ".\n")
	} else {
		b.WriteString("# Started from the built-in profiles " + joinAnd(names) + ".\n")
	}
	if len(unverified) > 0 {
		verb := "have"
		if len(unverified) == 1 {
			verb = "has"
		}
		b.WriteString("# UNVERIFIED: " + joinAnd(unverified) + " " + verb + " not been tried under masen yet.\n")
		b.WriteString("# Check every line, start with --dry-run and read the summary.\n")
	}
	if adapt {
		b.WriteString("# Lines marked \"adapt\" depend on your installation (paths, versions):\n")
		b.WriteString("# change them to match your machine before the first run.\n")
	}
	b.WriteString(idLines(physicalCwd))
	b.WriteString("#\n")
	b.WriteString(startersModes)

	writeKey(&b, "mounts", section(sel, mountItems(physicalCwd), true))
	writeKey(&b, "allow", section(sel, Starter.allowItems, false))
	writeKey(&b, "env", section(sel, Starter.envItems, false))
	return []byte(b.String())
}

// item is one line of a starter under a key: key tells which lines are the
// same (the path of a mount, the value otherwise), text is the YAML.
type item struct {
	key, text, comment string
	commented          bool
}

func mountItems(physicalCwd string) func(Starter) []item {
	return func(s Starter) []item {
		var out []item
		for _, m := range s.Mounts {
			path := m.Path
			if m.ClaudeFolder {
				path += claudeProject(physicalCwd)
			}
			out = append(out, item{key: path, text: path + ": " + m.Mode, comment: m.Comment})
		}
		return out
	}
}

// claudeProject returns the name Claude Code gives a folder's session folder:
// every character that isn't an ASCII letter or digit becomes one "-".
func claudeProject(folder string) string {
	var b strings.Builder
	for _, r := range folder {
		if r < 0x80 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return b.String()
}

func (s Starter) allowItems() []item {
	var out []item
	for _, a := range s.Allow {
		out = append(out, item{key: a.Value, text: "- " + a.Value, comment: a.Comment})
	}
	return out
}

func (s Starter) envItems() []item {
	var out []item
	for _, e := range s.Env {
		out = append(out, item{key: e.Value, text: "- " + e.Value, comment: e.Comment, commented: e.Commented})
	}
	return out
}

// section makes one block per picked starter from its items. A line an
// earlier starter already showed is written as a comment naming that starter.
// Only active lines count as listed: a commented alternative never hides a
// later active line with the same key. The same key with another text (one
// path with two modes) panics.
func section(sel []Starter, items func(Starter) []item, notes bool) []block {
	type first struct{ by, text string }
	active := map[string]first{} // keys listed active
	shown := map[string]first{}  // keys shown in any form
	var blocks []block
	for _, s := range sel {
		bl := block{title: s.Name + " (" + s.Title + ")"}
		if notes {
			bl.notes = s.Notes
		}
		for _, it := range items(s) {
			f, ok := active[it.key]
			if !ok && it.commented {
				f, ok = shown[it.key]
			}
			if ok {
				if f.text != it.text {
					panic(fmt.Sprintf("profile starters: %s lists %q, an earlier starter %q", s.Name, it.text, f.text))
				}
				bl.entries = append(bl.entries, entry{"  # " + it.text, "(listed under " + f.by + ")", false})
				continue
			}
			f = first{s.Name, it.text}
			if _, was := shown[it.key]; !was {
				shown[it.key] = f
			}
			if it.commented {
				bl.entries = append(bl.entries, entry{"  # " + it.text, it.comment, false})
			} else {
				active[it.key] = f
				bl.entries = append(bl.entries, entry{"  " + it.text, it.comment, true})
			}
		}
		blocks = append(blocks, bl)
	}
	return blocks
}

// writeKey writes one top-level key with its blocks. A key with no active
// entry is written commented out, so the text never has an empty key.
func writeKey(b *strings.Builder, key string, blocks []block) {
	active := false
	width := 0
	for _, bl := range blocks {
		for _, e := range bl.entries {
			active = active || e.active
			if len(e.text) > width {
				width = len(e.text)
			}
		}
	}
	if active {
		b.WriteString(key + ":\n")
	} else {
		b.WriteString("#" + key + ":\n")
	}
	for _, bl := range blocks {
		if len(bl.entries) == 0 {
			continue
		}
		b.WriteString("  # " + bl.title + "\n")
		for _, n := range bl.notes {
			b.WriteString("  # " + n + "\n")
		}
		for _, e := range bl.entries {
			b.WriteString(e.text + strings.Repeat(" ", width+3-len(e.text)) + "# " + e.comment + "\n")
		}
	}
}

func joinAnd(l []string) string {
	if len(l) == 1 {
		return l[0]
	}
	return strings.Join(l[:len(l)-1], ", ") + " and " + l[len(l)-1]
}
