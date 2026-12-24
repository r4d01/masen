package hostrun

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/r4d01/masen/internal/spec"
)

func TestParseMount(t *testing.T) {
	tests := []struct {
		in   string
		path string
		mode spec.Mode
	}{
		{"a", "a", spec.ModeRO},
		{"a:rw", "a", spec.ModeRW},
		{"a:hide", "a", spec.ModeHide},
		{"a:overlay", "a", spec.ModeOverlay},
		{"a:ro", "a", spec.ModeRO},
		{"/dev/ttyACM0:dev", "/dev/ttyACM0", spec.ModeDev},
		{"/data/a:b:ro", "/data/a:b", spec.ModeRO},
		{"a:b:rw", "a:b", spec.ModeRW},
	}
	for _, tt := range tests {
		got, err := parseMount(tt.in)
		if err != nil || got.Path != tt.path || got.Mode != tt.mode {
			t.Errorf("parseMount(%q) = %+v, %v, want %s %s", tt.in, got, err, tt.path, tt.mode)
		}
	}
}

func TestParseMountRefused(t *testing.T) {
	for _, in := range []string{".env:rww", "/data/a:b", "/data/a:b:", "a:", "a:RW"} {
		_, err := parseMount(in)
		if err == nil {
			t.Errorf("parseMount(%q) accepted", in)
			continue
		}
		for _, want := range []string{"hide, ro, overlay, rw or dev", "PATH:ro"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("parseMount(%q) error %q lacks %q", in, err, want)
			}
		}
	}
	if _, err := parseMount(":ro"); err == nil || !strings.Contains(err.Error(), "needs a path") {
		t.Errorf("parseMount(:ro) = %v", err)
	}
}

func TestParseFlags(t *testing.T) {
	o, err := parseFlags([]string{"--mount", "a:rw", "--mount=b", "true", "--mount", "-x"})
	if err != nil {
		t.Fatal(err)
	}
	if len(o.mounts) != 2 {
		t.Errorf("options = %+v", o)
	}
	if got := strings.Join(o.program, " "); got != "true --mount -x" {
		t.Errorf("program = %q", got)
	}
}

func TestParseFlagsErrors(t *testing.T) {
	for _, args := range [][]string{{"--bogus", "x"}, {"--mount", "", "x"}} {
		if _, err := parseFlags(args); err == nil {
			t.Errorf("parseFlags(%q) succeeded", args)
		}
	}
}

func TestParseFlagsAlone(t *testing.T) {
	for _, arg := range []string{"--edit", "-edit"} {
		o, err := parseFlags([]string{arg})
		if err != nil || len(o.program) != 0 || !o.edit {
			t.Errorf("parseFlags(%q) = %+v, %v", arg, o, err)
		}
	}
}

func TestParseFlagsExclusive(t *testing.T) {
	for _, args := range [][]string{
		{"--edit", "--mount", "x"},
		{"--mount", "x", "--edit"},
		{"--edit", "ls"},
	} {
		_, err := parseFlags(args)
		if err == nil || err.Error() != "--edit takes no other option except --workdir" {
			t.Errorf("parseFlags(%q) error = %v", args, err)
		}
	}
}

func TestParseFlagsAfterProgram(t *testing.T) {
	o, err := parseFlags([]string{"ls", "--edit"})
	if err != nil || o.edit || strings.Join(o.program, " ") != "ls --edit" {
		t.Errorf("got %+v, %v", o, err)
	}
}

func TestParseFlagsHelp(t *testing.T) {
	for _, args := range [][]string{{"--edit", "-h"}, {"-h", "--edit"}, {"--edit", "--help", "ls"}} {
		if _, err := parseFlags(args); !errors.Is(err, errHelp) {
			t.Errorf("parseFlags(%q) error = %v, want help", args, err)
		}
	}
}

func TestParseFlagsImport(t *testing.T) {
	for _, args := range [][]string{{"--import", "a.yaml.tmpl"}, {"--import=a.yaml.tmpl"}, {"-import", "a.yaml.tmpl"}} {
		o, err := parseFlags(args)
		if err != nil || o.importSrc != "a.yaml.tmpl" || o.edit || len(o.program) != 0 {
			t.Errorf("parseFlags(%q) = %+v, %v", args, o, err)
		}
	}
	o, err := parseFlags([]string{"ls", "--import", "x"})
	if err != nil || o.importSrc != "" || strings.Join(o.program, " ") != "ls --import x" {
		t.Errorf("after the program: %+v, %v", o, err)
	}
}

func TestParseFlagsImportErrors(t *testing.T) {
	const need = "--import needs a template file, a URL or a directory"
	const only = "--import takes no other option except --workdir"
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"--import", ""}, need},
		{[]string{"--import="}, need},
		{[]string{"--import"}, need},
		{[]string{"-import"}, need},
		{[]string{"--import", "a", "--import", "b"}, only},
		{[]string{"--import", "a", "--mount", "x"}, only},
		{[]string{"--mount", "x", "--import", "a"}, only},
		{[]string{"--import", "a", "--mount=x"}, only},
		{[]string{"--import", "a", "ls"}, only},
		{[]string{"--import", "a", "--edit"}, only},
		{[]string{"--edit", "--import", "a"}, "--edit takes no other option except --workdir"},
		{[]string{"--edit=false", "--import", "a", "--edit"}, only},
	} {
		if _, err := parseFlags(tt.args); err == nil || err.Error() != tt.want {
			t.Errorf("parseFlags(%q) error = %v, want %q", tt.args, err, tt.want)
		}
	}
	if _, err := parseFlags([]string{"--bogus", "--import"}); err == nil || strings.Contains(err.Error(), "--import needs") {
		t.Errorf("unknown flag before --import: %v", err)
	}
}

func TestParseFlagsHelpWithImport(t *testing.T) {
	for _, args := range [][]string{{"--import", "x", "-h"}, {"-h", "--import", "x"}} {
		if _, err := parseFlags(args); !errors.Is(err, errHelp) {
			t.Errorf("parseFlags(%q) error = %v, want help", args, err)
		}
	}
}

func TestParseFlagsPort(t *testing.T) {
	o, err := parseFlags([]string{"--port", "3000", "--port=8080:3001", "--mount", "a", "run", "--port", "x"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(o.ports, " "); got != "3000 8080:3001" {
		t.Errorf("ports = %q", got)
	}
	if got := strings.Join(o.program, " "); got != "run --port x" {
		t.Errorf("program = %q", got)
	}
	for _, args := range [][]string{{"--port", "", "x"}, {"--port"}} {
		if _, err := parseFlags(args); err == nil {
			t.Errorf("parseFlags(%q) succeeded", args)
		}
	}
	if _, err := parseFlags([]string{"--port", ""}); err == nil || !strings.Contains(err.Error(), "--port needs a mapping such as --port 8080:3000") {
		t.Errorf("empty value: %v", err)
	}
	for _, args := range [][]string{{"--edit", "--port", "3000"}, {"--port", "3000", "--edit"}} {
		if _, err := parseFlags(args); err == nil || err.Error() != "--edit takes no other option except --workdir" {
			t.Errorf("parseFlags(%q) error = %v", args, err)
		}
	}
	if _, err := parseFlags([]string{"--import", "a", "--port", "3000"}); err == nil || err.Error() != "--import takes no other option except --workdir" {
		t.Errorf("import with port: %v", err)
	}
}

func TestParseFlagsEntrypoint(t *testing.T) {
	o, err := parseFlags([]string{"--mount", "a", "--entrypoint=claude", "--port", "3000"})
	if err != nil || o.entrypoint != "claude" || len(o.program) != 0 || len(o.mounts) != 1 || len(o.ports) != 1 {
		t.Errorf("got %+v, %v", o, err)
	}
	o, err = parseFlags([]string{"ls", "--entrypoint", "x"})
	if err != nil || o.entrypoint != "" || strings.Join(o.program, " ") != "ls --entrypoint x" {
		t.Errorf("after the program: %+v, %v", o, err)
	}
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"--entrypoint", "a", "ls"}, "--entrypoint takes no program"},
		{[]string{"--entrypoint", "a", "--entrypoint", "b"}, "--entrypoint can be given only once"},
		{[]string{"--entrypoint", ""}, "--entrypoint needs a name"},
		{[]string{"--entrypoint"}, "--entrypoint needs a name"},
		{[]string{"--entrypoint", "a", "--edit"}, "--edit takes no other option except --workdir"},
		{[]string{"--import", "a", "--entrypoint", "a"}, "--import takes no other option except --workdir"},
	} {
		if _, err := parseFlags(tt.args); err == nil || err.Error() != tt.want {
			t.Errorf("parseFlags(%q) error = %v, want %q", tt.args, err, tt.want)
		}
	}
}

// manual/exit-codes.md quotes this message.
func TestMountModeErrorIsQuoted(t *testing.T) {
	_, err := parseMount("/data/a:b")
	if err == nil {
		t.Fatal("accepted")
	}
	want := `masen: --mount "/data/a:b": "b" is not a mount mode (use hide, ro, overlay, rw or dev); a path containing a colon needs an explicit mode, for example PATH:ro`
	if got := "masen: " + err.Error(); got != want {
		t.Errorf("error = %q, want %q", got, want)
	}
	page, err := os.ReadFile("../../manual/exit-codes.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), want) {
		t.Errorf("manual/exit-codes.md does not quote %q", want)
	}
}

func TestParseFlagsEditBadValue(t *testing.T) {
	_, err := parseFlags([]string{"--edit=x"})
	const want = `invalid boolean value "x" for -edit: strconv.ParseBool: parsing "x": invalid syntax`
	if err == nil || err.Error() != want {
		t.Errorf("parseFlags(--edit=x) error = %v, want %q", err, want)
	}
}

func TestParseFlagsEditImportWorkdir(t *testing.T) {
	for _, args := range [][]string{
		{"--edit", "--workdir", "d"},
		{"--workdir", "d", "--edit"},
		{"--workdir=d", "--import", "s"},
		{"--import", "s", "--workdir", "d"},
	} {
		o, err := parseFlags(args)
		if err != nil || o.workdir != "d" || o.workdirMode != "" || (!o.edit && o.importSrc != "s") {
			t.Errorf("parseFlags(%q) = %+v, %v", args, o, err)
		}
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--edit", "--workdir", "d:ro"}, "--edit takes no mode for --workdir"},
		{[]string{"--import", "s", "--workdir", "d:rw"}, "--import takes no mode for --workdir"},
		{[]string{"--edit", "--workdir", "a", "--workdir", "b"}, "--workdir can be given only once"},
		{[]string{"--edit", "--workdir", ""}, "--workdir needs a directory"},
		{[]string{"--edit", "--workdir", "d", "--mount", "x"}, "--edit takes no other option except --workdir"},
		{[]string{"--workdir", "d", "--import", "s", "--edit"}, "--import takes no other option except --workdir"},
		{[]string{"--workdir", "d", "--edit", "ls"}, "--edit takes no other option except --workdir"},
	} {
		if _, err := parseFlags(c.args); err == nil || err.Error() != c.want {
			t.Errorf("parseFlags(%q) error = %v, want %q", c.args, err, c.want)
		}
	}
}
