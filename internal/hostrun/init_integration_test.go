//go:build integration

package hostrun

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/r4d01/masen/internal/menu"
	"github.com/r4d01/masen/internal/profile"
)

func TestInitNewProfileSaved(t *testing.T) {
	f := newInitFixture(t)
	f.use(f.editor(`printf '%s' 'profileId: x
allow:
  - example.com
' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 0, msg)
	if msg != "masen: starting from the empty template\nsaved "+f.profilePath+"\n" {
		t.Errorf("stderr = %q", msg)
	}
	if got, _ := f.profileText(); got != goodText {
		t.Errorf("profile = %q", got)
	}
	for path, want := range map[string]os.FileMode{
		f.profilePath:                             0o600,
		filepath.Dir(f.profilePath):               0o700,
		filepath.Dir(filepath.Dir(f.profilePath)): 0o700,
	} {
		if st, err := os.Stat(path); err != nil || st.Mode().Perm() != want {
			t.Errorf("%s: %v %v", path, st, err)
		}
	}
	if n := f.tmpEntries(); len(n) != 0 {
		t.Errorf("TMPDIR not empty: %v", n)
	}
	// The copy has the profile's base name, and its folder is private.
	if c := f.calls(); len(c) != 1 || filepath.Base(c[0]) != filepath.Base(f.profilePath) || !strings.Contains(c[0], "masen-edit-") {
		t.Errorf("calls = %q", c)
	}
}

func TestInitDefaultProfileUsesFolder(t *testing.T) {
	f := newInitFixture(t)
	f.use(f.editor(`printf '%s' 'profileId: x
allow:
  - example.com
' > "$f"`))
	code, msg := f.simple("")
	wantCode(t, code, 0, msg)
	wantIn(t, msg, "saved "+filepath.Join(f.home, ".config", "masen", "project-"))
}

func TestInitMenuClaudeStartsFromStarterText(t *testing.T) {
	f := newInitFixture(t)
	f.pick(menu.Result{Selected: []int{claudeIndex(t)}}, nil)
	f.starterEditor()
	code, msg := f.simple("y\n")
	wantCode(t, code, 0, msg)
	if got, want := f.recordedCopy(), string(profile.StarterText(f.proj, []string{"Claude"})); got != want {
		t.Errorf("copy = %q, want %q", got, want)
	}
	wantIn(t, msg, "save it unchanged? [y/N] ", "saved "+f.profilePath)
	if got, _ := f.profileText(); got != f.recordedCopy() {
		t.Errorf("profile = %q", got)
	}
	fi, err := os.Stat(f.profilePath)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("profile mode: %v %v", fi, err)
	}
	f.wantNothingCreatedTmp()
	// The menu was given the rows, the title, the colour decision and the
	// fixture's channel, after notify.
	if f.menuMode != menu.Checkbox {
		t.Errorf("mode = %v", f.menuMode)
	}
	if want := "masen: new profile " + f.profilePath + "\nStart from (arrows move, Space selects, Enter confirms, Esc cancels):"; f.menuTitle != want {
		t.Errorf("title = %q", f.menuTitle)
	}
	rows := starterRows(profile.Starters())
	if strings.Join(f.menuRows, "\n") != strings.Join(rows, "\n") {
		t.Errorf("rows = %q", f.menuRows)
	}
	if !f.menuNotified {
		t.Error("notify had not been called before the menu")
	}
	if reflect.ValueOf(f.menuSignals).Pointer() != reflect.ValueOf(f.sigch).Pointer() {
		t.Error("the menu got another channel than notify")
	}
}

func TestInitMenuColor(t *testing.T) {
	for _, noColor := range []string{"", "1"} {
		f := newInitFixture(t)
		t.Setenv("NO_COLOR", noColor)
		f.pick(menu.Result{}, nil)
		f.starterEditor()
		f.simple("")
		if f.menuColor != (noColor == "") {
			t.Errorf("NO_COLOR=%q: color = %v", noColor, f.menuColor)
		}
	}
}

func TestInitMenuNothingSelectedGivesTemplate(t *testing.T) {
	f := newInitFixture(t)
	f.pick(menu.Result{}, nil)
	f.starterEditor()
	code, msg := f.simple("y\n")
	wantCode(t, code, 0, msg)
	if f.menuCalls != 1 {
		t.Errorf("menu calls = %d", f.menuCalls)
	}
	if got, want := f.recordedCopy(), string(profile.Template(f.proj)); got != want {
		t.Error("copy is not the template")
	}
	if strings.Contains(msg, "save it unchanged?") {
		t.Errorf("asked for the template: %s", msg)
	}
	wantIn(t, msg, "saved "+f.profilePath)
	f.wantNothingCreatedTmp()
}

func TestInitMenuCancelled(t *testing.T) {
	f := newInitFixture(t)
	f.pick(menu.Result{Cancelled: true}, nil)
	f.starterEditor()
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: cancelled; "+f.profilePath+" not changed")
	if len(f.calls()) != 0 {
		t.Error("the editor ran")
	}
	f.wantNothingCreated()
}

func TestInitMenuSignalResult(t *testing.T) {
	f := newInitFixture(t)
	f.pick(menu.Result{Signal: syscall.SIGTERM}, nil)
	f.starterEditor()
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: received SIGTERM; "+f.profilePath+" not changed")
	f.wantNothingCreated()
	if f.stopCalls != 1 {
		t.Errorf("stopNotify calls = %d", f.stopCalls)
	}
}

func TestInitMenuError(t *testing.T) {
	f := newInitFixture(t)
	f.pick(menu.Result{}, os.ErrInvalid)
	f.starterEditor()
	code, msg := f.simple("")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: "+os.ErrInvalid.Error()+"; "+f.profilePath+" not changed")
	f.wantNothingCreated()
}

func TestInitSaveUnchangedAnswers(t *testing.T) {
	for _, tc := range []struct {
		answers string
		saved   bool
	}{{"y\n", true}, {"YES\n", true}, {"n\n", false}, {"\n", false}, {"", false}, {"maybe\n", false}} {
		f := newInitFixture(t)
		f.pick(menu.Result{Selected: []int{claudeIndex(t)}}, nil)
		f.starterEditor()
		code, msg := f.simple(tc.answers)
		wantCode(t, code, 0, msg)
		wantIn(t, msg, "save it unchanged? [y/N] ")
		_, ok := f.profileText()
		if ok != tc.saved {
			t.Errorf("%q: saved = %v", tc.answers, ok)
		}
		if tc.saved {
			wantIn(t, msg, "saved "+f.profilePath)
		} else {
			wantIn(t, msg, "no changes, "+f.profilePath+" not saved")
			f.wantNothingCreated()
		}
		f.wantNothingCreatedTmp()
	}
}

func TestInitSignalAtSaveUnchangedPrompt(t *testing.T) {
	f := newInitFixture(t)
	// Both must be terminals for the menu; the stand-in answers for the pipes.
	f.pick(menu.Result{Selected: []int{claudeIndex(t)}}, nil)
	f.starterEditor()
	code, out := f.signalAtPrompt("save it unchanged? [y/N] ", syscall.SIGINT)
	wantCode(t, code, 125, out)
	wantIn(t, out, "masen: received SIGINT; "+f.profilePath+" not changed")
	f.wantNothingCreated()
}

func TestInitInvalidStarterThenRestoredAsksAgain(t *testing.T) {
	f := newInitFixture(t)
	f.pick(menu.Result{Selected: []int{claudeIndex(t)}}, nil)
	starter := string(profile.StarterText(f.proj, []string{"Claude"}))
	// First run: break the text. Second run: put the starting text back.
	f.use(f.editor(`if [ -e '` + f.rec + `.seen' ]; then cat > "$f" <<'EOF'
` + starter + `EOF
else
  : > '` + f.rec + `.seen'
  printf 'bogus: 1\n' > "$f"
fi`))
	code, msg := f.simple("y\ny\n")
	wantCode(t, code, 0, msg)
	if n := strings.Count(msg, "edit again? [y/N] "); n != 1 {
		t.Errorf("edit again asked %d times: %s", n, msg)
	}
	wantIn(t, msg, "save it unchanged? [y/N] ", "saved "+f.profilePath)
	if got, _ := f.profileText(); got != starter {
		t.Errorf("profile = %q", got)
	}
}

// --- dev entries ---

func TestInitNeedsTerminal(t *testing.T) {
	for _, tc := range []struct{ in, err bool }{{false, false}, {true, false}, {false, true}} {
		f := newInitFixture(t)
		f.stdinTTY, f.stderrTTY = tc.in, tc.err
		f.menuFn = nil // a call fails the test
		f.use(f.editor(`:`))
		// A group-writable profile folder still gives the terminal message.
		f.existing(goodText)
		os.Chmod(f.profilePath, 0o664)
		code, msg := f.simple("y\n")
		wantCode(t, code, 125, msg)
		if want := "masen: --init needs a terminal; " + f.profilePath + " not changed\n"; msg != want {
			t.Errorf("%+v: stderr = %q", tc, msg)
		}
		if len(f.calls()) != 0 || f.menuCalls != 0 || f.stopCalls != 0 {
			t.Errorf("%+v: something ran", tc)
		}
		f.wantNothingCreatedTmp()
	}
}

func TestInitTemplateSavedUnchanged(t *testing.T) {
	f := newInitFixture(t)
	f.use(f.editor(`:`))
	code, msg := f.simple("")
	wantCode(t, code, 0, msg)
	wantIn(t, msg, "masen: starting from the empty template", "saved "+f.profilePath)
	if strings.Contains(msg, "save it unchanged?") {
		t.Errorf("asked for the template: %s", msg)
	}
	if got, _ := f.profileText(); got != string(profile.Template(f.proj)) {
		t.Errorf("profile = %q", got)
	}
	if st, err := os.Stat(f.profilePath); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("mode: %v %v", st, err)
	}
	if st, err := os.Stat(filepath.Dir(f.profilePath)); err != nil || st.Mode().Perm() != 0o700 {
		t.Errorf("folder: %v %v", st, err)
	}
	f.wantNothingCreatedTmp()
}

const oldText = "profileId: x\nallow:\n  - old.example\n"

func TestInitOverwriteDeclined(t *testing.T) {
	for _, answers := range []string{"n\n", "\n", "", "ye\n"} {
		f := newInitFixture(t)
		f.existing(oldText)
		f.menuFn = nil
		f.use(f.editor(`:`))
		code, msg := f.simple(answers)
		wantCode(t, code, 125, msg)
		wantIn(t, msg, f.profilePath+" already exists and will be overwritten. Continue? [y/N] ", "masen: "+f.profilePath+" not changed\n")
		if got, _ := f.profileText(); got != oldText {
			t.Errorf("%q: profile = %q", answers, got)
		}
		if f.menuCalls != 0 || len(f.calls()) != 0 {
			t.Errorf("%q: menu or editor ran", answers)
		}
		f.wantNothingCreatedTmp()
	}
}

func TestInitOverwriteAccepted(t *testing.T) {
	f := newInitFixture(t)
	f.existing(oldText)
	os.Chmod(f.profilePath, 0o640)
	f.use(f.editor(`printf 'profileId: x\nallow:\n  - new.example\n' > "$f"`))
	code, msg := f.simple("YES\n")
	wantCode(t, code, 0, msg)
	if got, _ := f.profileText(); got != "profileId: x\nallow:\n  - new.example\n" {
		t.Errorf("profile = %q", got)
	}
	if st, _ := os.Stat(f.profilePath); st.Mode().Perm() != 0o640 {
		t.Errorf("mode = %v", st.Mode())
	}
}

func TestInitOverwriteEditorFailsKeepsOld(t *testing.T) {
	f := newInitFixture(t)
	f.existing(oldText)
	f.use(f.editor(`printf 'profileId: x\n' > "$f"; exit 3`))
	code, msg := f.simple("y\n")
	wantCode(t, code, 125, msg)
	if got, _ := f.profileText(); got != oldText {
		t.Errorf("profile = %q", got)
	}
	f.wantNothingCreatedTmp()
}

func TestInitRefusedProfileBeforeQuestion(t *testing.T) {
	f := newInitFixture(t)
	f.existing(oldText)
	os.Chmod(f.profilePath, 0o664)
	f.menuFn = nil
	code, msg := f.simple("y\n")
	wantCode(t, code, 125, msg)
	if strings.Contains(msg, "Continue?") || f.menuCalls != 0 {
		t.Errorf("asked: %s", msg)
	}
}

func TestInitSignalAtOverwriteQuestion(t *testing.T) {
	f := newInitFixture(t)
	f.existing(oldText)
	f.menuFn = nil
	code, out := f.signalAtPrompt("Continue? [y/N] ", syscall.SIGTERM)
	wantCode(t, code, 125, out)
	wantIn(t, out, "masen: received SIGTERM; "+f.profilePath+" not changed")
	if got, _ := f.profileText(); got != oldText {
		t.Errorf("profile = %q", got)
	}
}

func TestInitMissingProfileID(t *testing.T) {
	f := newInitFixture(t)
	f.pick(menu.Result{Selected: []int{claudeIndex(t)}}, nil)
	f.use(f.editor(`grep -v '^profileId' "$f" > "$f.new"; mv "$f.new" "$f"`))
	code, msg := f.simple("n\n")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "masen: "+f.profilePath+": profileId is missing: add profileId: "+strconv.Quote(f.proj)+"\n", "edit again? [y/N] ")
	f.wantNothingCreated()
}

func TestInitStartersUnchangedDeclinedExitsZero(t *testing.T) {
	f := newInitFixture(t)
	f.pick(menu.Result{Selected: []int{claudeIndex(t)}}, nil)
	f.use(f.editor(`:`))
	code, msg := f.simple("n\n")
	wantCode(t, code, 0, msg)
	wantIn(t, msg, "masen: starting from Claude", "save it unchanged? [y/N] ", "no changes, "+f.profilePath+" not saved")
	f.wantNothingCreated()
}

// --- cloning ---

func (f *editFixture) other(name, text string) {
	f.t.Helper()
	dir := filepath.Dir(f.profilePath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

// others writes two valid profiles, one without profileId, one invalid and
// a claude.yaml.
func (f *editFixture) others() {
	f.other("project-aaa.yaml", "profileId: zeta\nallow:\n  - example.com\n")
	f.other("project-bbb.yaml", "profileId: alpha\nallow:\n  - example.org\n")
	f.other("project-ccc.yaml", "allow:\n  - example.com\n")
	f.other("project-ddd.yaml", "bogus: 1\n")
	f.other("claude.yaml", "profileId: c\n")
}

func (f *editFixture) wantNoProfile() {
	f.t.Helper()
	if _, ok := f.profileText(); ok {
		f.t.Error("profile was created")
	}
	f.wantNothingCreatedTmp()
}

const leftNote = "masen: not offered for cloning (fails masen's checks or has no profileId): project-ccc.yaml, project-ddd.yaml\n"

func TestInitCloneYes(t *testing.T) {
	f := newInitFixture(t)
	f.others()
	f.pick(menu.Result{Selected: []int{1}}, nil)
	f.starterEditor()
	code, msg := f.simple("y\ny\n")
	wantCode(t, code, 0, msg)
	wantIn(t, msg, leftNote, "Clone existing? [y/n] ", "masen: cloning zeta\n", "save it unchanged? [y/N] ", "saved "+f.profilePath)
	if f.menuMode != menu.Single || strings.Join(f.menuRows, ",") != "alpha,zeta" {
		t.Errorf("mode %v rows %q", f.menuMode, f.menuRows)
	}
	if want := "masen: new profile " + f.profilePath + "\nClone (arrows move, Enter picks, Esc cancels):"; f.menuTitle != want {
		t.Errorf("title = %q", f.menuTitle)
	}
	cands, _, err := profile.Candidates(f.home, f.proj)
	if err != nil {
		t.Fatal(err)
	}
	var zeta profile.Candidate
	for _, c := range cands {
		if c.Profile.ID == "zeta" {
			zeta = c
		}
	}
	if got := f.recordedCopy(); got != string(profile.CloneText(f.proj, zeta)) {
		t.Errorf("copy = %q", got)
	}
	if fi, err := os.Stat(f.profilePath); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("mode: %v %v", fi, err)
	}
}

func TestInitCloneNoUsesStarterMenu(t *testing.T) {
	f := newInitFixture(t)
	f.others()
	f.starterEditor()
	code, msg := f.simple("N\n")
	wantCode(t, code, 0, msg)
	if f.menuCalls != 1 || f.menuMode != menu.Checkbox {
		t.Errorf("calls %d mode %v", f.menuCalls, f.menuMode)
	}
	wantIn(t, msg, leftNote)
}

func TestInitCloneBadAnswerCancels(t *testing.T) {
	for _, in := range []string{"\n", "x\n", ""} {
		f := newInitFixture(t)
		f.others()
		f.menuFn = nil
		code, msg := f.simple(in)
		wantCode(t, code, 125, msg)
		wantIn(t, msg, "cancelled; "+f.profilePath+" not changed")
		f.wantNoProfile()
		if f.menuCalls != 0 || len(f.calls()) != 0 {
			t.Errorf("%q: menu or editor ran", in)
		}
	}
}

func TestInitCloneNoCandidateSkipsQuestion(t *testing.T) {
	f := newInitFixture(t)
	f.other("project-ccc.yaml", "allow:\n  - example.com\n")
	f.other("project-ddd.yaml", "bogus: 1\n")
	f.starterEditor()
	code, msg := f.simple("")
	wantCode(t, code, 0, msg)
	wantIn(t, msg, leftNote)
	if strings.Contains(msg, "Clone existing?") || f.menuMode != menu.Checkbox || f.menuCalls != 1 {
		t.Errorf("asked or wrong menu: %s", msg)
	}
}

func TestInitCloneSpecCheckFailureLeftOut(t *testing.T) {
	f := newInitFixture(t)
	f.other("project-aaa.yaml", "profileId: ok\nallow:\n  - example.com\n")
	f.other("project-bbb.yaml", "profileId: bad\nmounts:\n  /proc/x: rw\nallow:\n  - example.com\n")
	f.pick(menu.Result{Selected: []int{0}}, nil)
	f.starterEditor()
	code, msg := f.simple("y\nn\n")
	wantCode(t, code, 0, msg)
	wantIn(t, msg, "project-bbb.yaml")
	if strings.Join(f.menuRows, ",") != "ok" {
		t.Errorf("rows = %q", f.menuRows)
	}
}

func TestInitCloneUnchangedDeclined(t *testing.T) {
	f := newInitFixture(t)
	f.others()
	f.pick(menu.Result{Selected: []int{0}}, nil)
	f.starterEditor()
	code, msg := f.simple("y\nn\n")
	wantCode(t, code, 0, msg)
	wantIn(t, msg, "no changes")
	f.wantNoProfile()
}

func TestInitCloneMenuOutcomes(t *testing.T) {
	for name, tc := range map[string]struct {
		res  menu.Result
		err  error
		want string
	}{
		"cancel": {menu.Result{Cancelled: true}, nil, "cancelled; "},
		"signal": {menu.Result{Signal: syscall.SIGTERM}, nil, "received SIGTERM; "},
		"error":  {menu.Result{}, os.ErrInvalid, os.ErrInvalid.Error() + "; "},
	} {
		f := newInitFixture(t)
		f.others()
		f.pick(tc.res, tc.err)
		code, msg := f.simple("y\n")
		wantCode(t, code, 125, name+msg)
		wantIn(t, msg, "masen: "+tc.want+f.profilePath+" not changed")
		f.wantNoProfile()
	}
}

func TestInitCloneReadError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads everything")
	}
	f := newInitFixture(t)
	f.others()
	dir := filepath.Dir(f.profilePath)
	os.Chmod(dir, 0o100)
	defer os.Chmod(dir, 0o700)
	code, msg := f.simple("y\n")
	wantCode(t, code, 125, msg)
	wantIn(t, msg, "not changed")
}

func TestInitCloneSignalAtQuestion(t *testing.T) {
	f := newInitFixture(t)
	f.others()
	f.menuFn = nil
	code, out := f.signalAtPrompt("Clone existing? [y/n] ", syscall.SIGINT)
	wantCode(t, code, 125, out)
	wantIn(t, out, "masen: received SIGINT; "+f.profilePath+" not changed")
	f.wantNoProfile()
}

func TestInitCloneWithOverwrite(t *testing.T) {
	f := newInitFixture(t)
	f.existing(oldText)
	f.others()
	f.pick(menu.Result{Selected: []int{0}}, nil)
	f.starterEditor()
	code, msg := f.simple("y\ny\nn\n")
	wantCode(t, code, 0, msg)
	wantIn(t, msg, "Continue? [y/N] ", "Clone existing? [y/n] ")
	if strings.Join(f.menuRows, ",") != "alpha,zeta" {
		t.Errorf("rows = %q", f.menuRows)
	}
	if got, _ := f.profileText(); got != oldText {
		t.Errorf("profile = %q", got)
	}
}
