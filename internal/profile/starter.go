package profile

import (
	"fmt"
	"strings"
)

// MountLine is one mounts entry of a starter.
type MountLine struct {
	Path, Mode, Comment string
	Adapt               bool // depends on the installation; Comment ends with "adapt"
}

// AllowLine is one allow entry of a starter.
type AllowLine struct{ Value, Comment string }

// EnvLine is one env entry of a starter. Commented entries are alternatives
// shown as comments.
type EnvLine struct {
	Value, Comment string
	Commented      bool
}

// Starter is a built-in starting profile, offered by --edit for a new profile.
// It is copied into the editing text once and never read at run time.
type Starter struct {
	Name, Title string
	Verified    bool
	Mounts      []MountLine
	Allow       []AllowLine
	Env         []EnvLine
}

var starters = []Starter{
	{
		Name: "Claude", Title: "Claude Code",
		Mounts: []MountLine{
			{"~/.local/share/claude", "ro", "the installed program; adapt", true},
			{"~/.local/bin/claude", "ro", "its launcher; adapt", true},
			{"~/.claude/.credentials.json", "rw", "credentials; rw keeps refreshes, overlay loses them", false},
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
			{"~/.nvm/versions/node/v24.0.0", "ro", "the Node.js and the npm prefix that hold codex; adapt", true},
			{"~/.codex/auth.json", "rw", "credentials; rw keeps refreshes, overlay loses them", false},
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
}

// Starters returns the built-in starting profiles in menu order. The result is
// a copy.
func Starters() []Starter {
	out := make([]Starter, len(starters))
	for i, s := range starters {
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
func StarterText(name, physicalCwd string, picked []string) []byte {
	if len(picked) == 0 {
		panic("profile.StarterText: no starter picked")
	}
	var sel []Starter
	for _, p := range picked {
		found := false
		for _, s := range Starters() {
			if s.Name == p {
				sel = append(sel, s)
				found = true
				break
			}
		}
		if !found {
			panic(fmt.Sprintf("profile.StarterText: unknown starter %q", p))
		}
	}
	return render(sel, name, physicalCwd)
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
	entries []entry
}

func render(sel []Starter, name, physicalCwd string) []byte {
	var b strings.Builder
	b.WriteString(header(name, physicalCwd))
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
	b.WriteString("#\n")
	b.WriteString(startersModes)

	// mounts
	seenMode := map[string]string{} // path -> mode
	seenBy := map[string]string{}   // path or value -> starter name
	var blocks []block
	for _, s := range sel {
		bl := block{title: s.Name + " (" + s.Title + ")"}
		for _, m := range s.Mounts {
			text := m.Path + ": " + m.Mode
			if mode, ok := seenMode[m.Path]; ok {
				if mode != m.Mode {
					panic(fmt.Sprintf("profile starters: %s lists %s as %s, an earlier starter as %s", s.Name, m.Path, m.Mode, mode))
				}
				bl.entries = append(bl.entries, entry{"  # " + text, "(listed under " + seenBy[m.Path] + ")", false})
				continue
			}
			seenMode[m.Path], seenBy[m.Path] = m.Mode, s.Name
			bl.entries = append(bl.entries, entry{"  " + text, m.Comment, true})
		}
		blocks = append(blocks, bl)
	}
	writeKey(&b, "mounts", blocks)

	// allow
	seenBy = map[string]string{}
	blocks = nil
	for _, s := range sel {
		bl := block{title: s.Name + " (" + s.Title + ")"}
		for _, a := range s.Allow {
			text := "- " + a.Value
			if by, ok := seenBy[a.Value]; ok {
				bl.entries = append(bl.entries, entry{"  # " + text, "(listed under " + by + ")", false})
				continue
			}
			seenBy[a.Value] = s.Name
			bl.entries = append(bl.entries, entry{"  " + text, a.Comment, true})
		}
		blocks = append(blocks, bl)
	}
	writeKey(&b, "allow", blocks)

	// env
	seenBy = map[string]string{}
	blocks = nil
	for _, s := range sel {
		bl := block{title: s.Name + " (" + s.Title + ")"}
		for _, e := range s.Env {
			text := "- " + e.Value
			if by, ok := seenBy[e.Value]; ok {
				bl.entries = append(bl.entries, entry{"  # " + text, "(listed under " + by + ")", false})
				continue
			}
			seenBy[e.Value] = s.Name
			if e.Commented {
				bl.entries = append(bl.entries, entry{"  # " + text, e.Comment, false})
			} else {
				bl.entries = append(bl.entries, entry{"  " + text, e.Comment, true})
			}
		}
		blocks = append(blocks, bl)
	}
	writeKey(&b, "env", blocks)
	return []byte(b.String())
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
		for _, e := range bl.entries {
			b.WriteString(e.text + strings.Repeat(" ", width+3-len(e.text)) + "# " + e.comment + "\n")
		}
	}
}

func joinAnd(l []string) string {
	switch len(l) {
	case 1:
		return l[0]
	case 2:
		return l[0] + " and " + l[1]
	}
	return strings.Join(l[:len(l)-1], ", ") + " and " + l[len(l)-1]
}
