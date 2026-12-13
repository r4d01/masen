package profile

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// subsets returns every non-empty subset of names, in order.
func subsets(names []string) [][]string {
	var out [][]string
	for mask := 1; mask < 1<<len(names); mask++ {
		var s []string
		for i, n := range names {
			if mask&(1<<i) != 0 {
				s = append(s, n)
			}
		}
		out = append(out, s)
	}
	return out
}

func starterNames() []string {
	var n []string
	for _, s := range Starters() {
		n = append(n, s.Name)
	}
	return n
}

func single(t *testing.T, name string) Profile {
	t.Helper()
	p, err := Parse(StarterText("/x", []string{name}))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestStartersOrderAndFlags(t *testing.T) {
	s := Starters()
	if len(s) != 4 || s[0].Name != "Claude" || s[1].Name != "Codex" || s[2].Name != "Git" || s[3].Name != "GitHub CLI" {
		t.Fatalf("starters: %+v", s)
	}
	for _, x := range s {
		if x.Verified {
			t.Errorf("%s is verified", x.Name)
		}
	}
	s[0].Mounts[0].Path = "changed"
	if Starters()[0].Mounts[0].Path == "changed" {
		t.Error("Starters returns shared data")
	}
}

func TestStarterContent(t *testing.T) {
	for _, s := range Starters() {
		for _, m := range s.Mounts {
			if !strings.HasPrefix(m.Path, "~/") {
				t.Errorf("%s: path %q is not a ~ path", s.Name, m.Path)
			}
			if m.Mode == "dev" || !ValidMode(m.Mode) {
				t.Errorf("%s: mode %q", s.Name, m.Mode)
			}
			if m.Comment == "" || (m.Adapt && !strings.HasSuffix(m.Comment, "adapt")) {
				t.Errorf("%s: comment of %s: %q", s.Name, m.Path, m.Comment)
			}
		}
		for _, a := range s.Allow {
			if a.Comment == "" {
				t.Errorf("%s: allow %s has no comment", s.Name, a.Value)
			}
		}
		for _, e := range s.Env {
			if e.Comment == "" {
				t.Errorf("%s: env %s has no comment", s.Name, e.Value)
			}
			if strings.Contains(e.Value, "=") {
				t.Errorf("%s: env %q holds a value", s.Name, e.Value)
			}
		}
	}
	// No two starters give one path different modes.
	for _, a := range Starters() {
		for _, b := range Starters() {
			for _, ma := range a.Mounts {
				for _, mb := range b.Mounts {
					if ma.Path == mb.Path && ma.Mode != mb.Mode {
						t.Errorf("%s and %s: %s is %s and %s", a.Name, b.Name, ma.Path, ma.Mode, mb.Mode)
					}
				}
			}
		}
	}
}

func TestStarterTextCombinations(t *testing.T) {
	cwds := []struct{ cwd string }{
		{"/ignored"}, {"/home/you/p"}, {"/home/you/a\nmounts: {x: rw}"}, {"/a\u2028b: c"},
		{"/home/you/a: b"}, {"/home/you/a #b"}, {`/home/you/"q'`}, {"/home/you/é"},
	}
	all := Starters()
	for _, sub := range subsets(starterNames()) {
		for _, c := range cwds {
			text := string(StarterText(c.cwd, sub))
			p, err := Parse([]byte(text))
			if err != nil {
				t.Fatalf("%v %q: %v\n%s", sub, c.cwd, err, text)
			}
			if p.ID != c.cwd {
				t.Errorf("%v %q: ID %q", sub, c.cwd, p.ID)
			}
			if err := specCheck(p); err != nil {
				t.Errorf("%v: spec.Check: %v", sub, err)
			}

			// Ordered union without duplicates.
			var wantM Mounts
			var wantA, wantE []string
			seen := map[string]bool{}
			add := func(k string) bool {
				if seen[k] {
					return false
				}
				seen[k] = true
				return true
			}
			for _, name := range sub {
				for _, s := range all {
					if s.Name != name {
						continue
					}
					for _, m := range s.Mounts {
						path := m.Path
						if m.ClaudeFolder {
							path += claudeProject(c.cwd)
						}
						if add("m" + path) {
							wantM = append(wantM, Mount{path, m.Mode})
						}
					}
					for _, a := range s.Allow {
						if add("a" + a.Value) {
							wantA = append(wantA, a.Value)
						}
					}
					for _, e := range s.Env {
						if !e.Commented && add("e"+e.Value) {
							wantE = append(wantE, e.Value)
						}
					}
				}
			}
			if len(p.Mounts) != len(wantM) {
				t.Fatalf("%v: mounts %+v want %+v", sub, p.Mounts, wantM)
			}
			for i := range wantM {
				if p.Mounts[i] != wantM[i] {
					t.Errorf("%v: mount %d: %+v want %+v", sub, i, p.Mounts[i], wantM[i])
				}
			}
			if strings.Join(p.Allow, ",") != strings.Join(wantA, ",") || strings.Join(p.Env, ",") != strings.Join(wantE, ",") {
				t.Errorf("%v: allow %v env %v; want %v %v", sub, p.Allow, p.Env, wantA, wantE)
			}

			// Header and comments.
			lines := strings.Split(text, "\n")
			if !strings.HasPrefix(lines[0], "# masen profile for ") || !strings.HasPrefix(lines[1], "# (the file name") {
				t.Errorf("header: %q", lines[:2])
			}
			head := text[:strings.Index(text, "\nmounts:\n")]
			if !strings.Contains(head, "UNVERIFIED") {
				t.Errorf("%v: no UNVERIFIED", sub)
			}
			adapt := false
			for _, name := range sub {
				if !strings.Contains(head, name+" (") || !regexp.MustCompile(`UNVERIFIED: [^\n]*\b`+name+`\b`).MatchString(head) {
					t.Errorf("%v: header does not name %s", sub, name)
				}
				for _, s := range all {
					for _, m := range s.Mounts {
						if s.Name == name && m.Adapt {
							adapt = true
						}
					}
				}
			}
			if adapt != strings.Contains(head, `"adapt"`) {
				t.Errorf("%v: adapt lines %v", sub, adapt)
			}
			for _, l := range lines[1:] {
				if l == "" || strings.HasPrefix(l, "#") || strings.HasPrefix(l, "profileId: ") || strings.HasSuffix(l, ":") && !strings.HasPrefix(l, " ") {
					continue
				}
				if !strings.Contains(l, " # ") {
					t.Errorf("%v: line without comment: %q", sub, l)
				}
			}
		}
	}
}

func TestClaudeProject(t *testing.T) {
	for in, want := range map[string]string{
		"/home/you/src/my_project": "-home-you-src-my-project",
		"/home/you/é":              "-home-you--",
		"/a\nb":                    "-a-b",
		"/a b.c":                   "-a-b-c",
		"/Ab9":                     "-Ab9",
	} {
		if got := claudeProject(in); got != want {
			t.Errorf("claudeProject(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStarterGolden(t *testing.T) {
	got := string(StarterText("/home/you/src/myproject", []string{"Claude", "Git", "GitHub CLI"}))
	want := []string{
		"# Started from the built-in profiles Claude (Claude Code), Git (git) and GitHub CLI (gh).",
		"# UNVERIFIED: Claude, Git and GitHub CLI have not been tried under masen yet.",
		"profileId: \"/home/you/src/myproject\"",
		"mounts:",
		"~/.local/share/claude: ro # the installed program; adapt",
		"~/.local/bin/claude: ro # its launcher; adapt",
		"~/.claude/.credentials.json: rw # credentials; rw keeps refreshes, overlay loses them",
		"~/.claude.json: overlay # stops the theme and trust prompts; overlay: holds mcpServers",
		"~/.claude/settings.json: overlay # e.g. permissions.defaultMode; overlay: holds hooks",
		"~/.claude/projects/-home-you-src-myproject: rw # this folder's sessions; must exist: mkdir -p it",
		"# Git (git)",
		"~/.gitconfig: ro # your identity and settings; some setups use ~/.config/git/config; adapt",
		"# GitHub CLI (gh)",
		"# hosts.yml in ~/.config/gh/ can hold your GitHub token in plain text;",
		"~/.config/gh/: ro # gh's settings and login; may hold the token",
		"allow:",
		"- api.anthropic.com # model requests",
		"- platform.claude.com # token exchange and refresh",
		"- claude.ai # account authentication",
		"- github.com # git over HTTPS",
		"# - github.com # (listed under Git)",
		"- api.github.com # the GitHub API",
		"env:",
		"- CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC # optional: turns off updater, telemetry and the like",
		"# - CLAUDE_CODE_OAUTH_TOKEN # instead of the credentials file (from `claude setup-token`)",
		"# - ANTHROPIC_API_KEY # or an API key, instead of the credentials file",
		"# - GH_TOKEN # instead of mounting ~/.config/gh/",
	}
	var lines []string
	for _, l := range strings.Split(got, "\n") {
		lines = append(lines, strings.Join(strings.Fields(strings.TrimSpace(l)), " "))
	}
	pos := 0
	for _, w := range want {
		found := false
		for ; pos < len(lines); pos++ {
			if lines[pos] == w {
				found = true
				pos++
				break
			}
		}
		if !found {
			t.Fatalf("line %q missing or out of order:\n%s", w, got)
		}
	}
	// Notes only in the mounts block.
	if strings.Count(got, "hosts.yml in") != 1 || strings.Count(got, "updater fails") != 1 {
		t.Errorf("notes:\n%s", got)
	}
	// A note of a starter that isn't picked is absent.
	if strings.Contains(string(StarterText("/x", []string{"Codex"})), "updater fails") {
		t.Error("Claude note in Codex text")
	}
}

func TestStarterTextSharedAndCommentedKey(t *testing.T) {
	// Claude alone: env has an active entry. Codex alone: env is commented out.
	codex := string(StarterText("", []string{"Codex"}))
	if !strings.Contains(codex, "\n#env:\n") || strings.Contains(codex, "\nenv:\n") {
		t.Errorf("Codex env key:\n%s", codex)
	}
	if !strings.Contains(string(StarterText("", []string{"Claude"})), "\nenv:\n") {
		t.Error("Claude env key not active")
	}
}

func TestRenderSharedEntries(t *testing.T) {
	a := Starter{Name: "A", Title: "Tool A",
		Mounts: []MountLine{{Path: "~/shared", Mode: "ro", Comment: "x"}, {Path: "~/a", Mode: "rw", Comment: "x"}},
		Allow:  []AllowLine{{"h.example", "x"}},
		Env:    []EnvLine{{"TOK", "x", true}}}
	b := Starter{Name: "B", Title: "Tool B", Verified: true,
		Mounts: []MountLine{{Path: "~/shared", Mode: "ro", Comment: "x"}},
		Allow:  []AllowLine{{"h.example", "x"}, {"i.example", "x"}},
		Env:    []EnvLine{{"TOK", "x", true}}}
	text := string(render([]Starter{a, b}, "/x"))
	for _, w := range []string{"# ~/shared: ro", "(listed under A)", "# - h.example", "#env:"} {
		if !strings.Contains(text, w) {
			t.Errorf("missing %q:\n%s", w, text)
		}
	}
	if strings.Contains(text, "UNVERIFIED: A and B") || !strings.Contains(text, "UNVERIFIED: A has not") {
		t.Errorf("unverified line:\n%s", text)
	}
	if strings.Contains(text, `"adapt"`) {
		t.Errorf("adapt lines without Adapt entries:\n%s", text)
	}
	p, err := Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Mounts) != 2 || len(p.Allow) != 2 || len(p.Env) != 0 {
		t.Errorf("decoded: %+v", p)
	}
}

func TestRenderCommentedAlternatives(t *testing.T) {
	a := Starter{Name: "A", Title: "Tool A", Env: []EnvLine{{"X", "alt a", true}}}
	b := Starter{Name: "B", Title: "Tool B", Env: []EnvLine{{"X", "own b", false}}}
	c := Starter{Name: "C", Title: "Tool C", Env: []EnvLine{{"X", "again c", false}}}
	d := Starter{Name: "D", Title: "Tool D", Env: []EnvLine{{"X", "alt d", true}}}

	text := string(render([]Starter{a, b}, "/x"))
	if !strings.Contains(text, "\n  # - X") || !strings.Contains(text, "\n  - X ") || !strings.Contains(text, "# own b") {
		t.Errorf("later active X not written:\n%s", text)
	}
	p, err := Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Env) != 1 || p.Env[0] != "X" {
		t.Errorf("decoded env: %v", p.Env)
	}

	// X now counts as listed by B: C and D repeat it as comments.
	text = string(render([]Starter{a, b, c, d}, "/x"))
	if strings.Count(text, "(listed under B)") != 2 || strings.Count(text, "\n  - X ") != 1 {
		t.Errorf("repeats:\n%s", text)
	}
	// A repeated commented alternative names the starter that showed it first.
	text = string(render([]Starter{a, d}, "/x"))
	if !strings.Contains(text, "(listed under A)") || strings.Contains(text, "alt d") {
		t.Errorf("commented repeat:\n%s", text)
	}
}

func mustPanic(t *testing.T, what string, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s: no panic", what)
		}
	}()
	f()
}

func TestStarterTextPanics(t *testing.T) {
	mustPanic(t, "empty", func() { StarterText("", nil) })
	mustPanic(t, "unknown", func() { StarterText("", []string{"Nope"}) })
	mustPanic(t, "conflict", func() {
		render([]Starter{
			{Name: "A", Mounts: []MountLine{{Path: "~/p", Mode: "ro", Comment: "x"}}},
			{Name: "B", Mounts: []MountLine{{Path: "~/p", Mode: "rw", Comment: "x"}}},
		}, "")
	})
}

// readmeBlock returns the first yaml block after the line starting with marker.
func readmeBlock(t *testing.T, marker string) string {
	t.Helper()
	data, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	for i, l := range lines {
		if !strings.HasPrefix(l, marker) {
			continue
		}
		for j := i + 1; j < len(lines); j++ {
			if lines[j] == "```yaml" {
				var b []string
				for k := j + 1; k < len(lines) && lines[k] != "```"; k++ {
					b = append(b, lines[k])
				}
				return strings.Join(b, "\n") + "\n"
			}
		}
		t.Fatalf("README section \"Running coding agents\": no yaml block after %q", marker)
	}
	t.Fatalf("README section \"Running coding agents\": no line starting with %q", marker)
	return ""
}

func TestStartersMatchREADME(t *testing.T) {
	const readmeCwd = "/home/you/src/myproject"
	for marker, name := range map[string]string{"**Claude Code.**": "Claude", "**Codex.**": "Codex", "**Git.**": "Git", "**GitHub CLI.**": "GitHub CLI"} {
		r, err := Parse([]byte(readmeBlock(t, marker)))
		if err != nil {
			t.Fatalf("%s: README block: %v", name, err)
		}
		sp, err := Parse(StarterText(readmeCwd, []string{name}))
		if err != nil {
			t.Fatal(err)
		}
		s := sp
		if len(r.Mounts) != len(s.Mounts) {
			t.Fatalf("%s: mounts README %+v starter %+v", name, r.Mounts, s.Mounts)
		}
		for i := range r.Mounts {
			if r.Mounts[i] != s.Mounts[i] {
				t.Errorf("%s: mount %d: README %+v starter %+v", name, i, r.Mounts[i], s.Mounts[i])
			}
		}
		if strings.Join(r.Allow, ",") != strings.Join(s.Allow, ",") {
			t.Errorf("%s: allow README %v starter %v", name, r.Allow, s.Allow)
		}
		if strings.Join(r.Env, ",") != strings.Join(s.Env, ",") {
			t.Errorf("%s: env README %v starter %v", name, r.Env, s.Env)
		}
	}
}
