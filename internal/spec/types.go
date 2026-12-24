// Package spec turns project file data, --mount entries, the working directory and
// the host environment into an ordered, checked Spec. It is pure logic. It only
// reads the host file system (Lstat, Readlink, EvalSymlinks, Glob) and imports
// only the standard library.
//
// PrepareSources checks the project file values one time and keeps the parsed result. Build
// takes that result, the --mount and --port entries and the environment.
//
// The private /tmp and /run, the minimal /dev and the new /proc are fixed parts
// of the sandbox. They do not appear in Spec.Mounts. The default home directory
// appears as a "hide" directory mount at $HOME, so replacing it is the same as
// replacing any other default.
package spec

import "fmt"

// Mode is how the sandbox shows a path.
type Mode string

// The five mount modes.
const (
	ModeHide    Mode = "hide"
	ModeRO      Mode = "ro"
	ModeOverlay Mode = "overlay"
	ModeRW      Mode = "rw"
	ModeDev     Mode = "dev" // device nodes only
)

// ParseMode parses a mode name. The empty string means ro.
func ParseMode(s string) (Mode, error) {
	switch Mode(s) {
	case "":
		return ModeRO, nil
	case ModeHide, ModeRO, ModeOverlay, ModeRW, ModeDev:
		return Mode(s), nil
	}
	return "", fmt.Errorf("unknown mount mode %q (use hide, ro, overlay, rw or dev)", s)
}

// Writable reports whether the agent can change the content of the mount on the
// host or in an overlay layer.
func (m Mode) writable() bool { return m == ModeRW || m == ModeOverlay }

// Origin tells which source a grant comes from. The zero value is the default
// of masen.
type Origin struct {
	kind    originKind
	profile string // the name of the profile, for a profile origin
}

type originKind int

const (
	kindDefault originKind = iota
	kindTopLevel
	kindProfile
	kindCLI
)

// The origins that need no name.
var (
	OriginDefault = Origin{}
	OriginProject = Origin{kind: kindTopLevel} // the top level of the project file
	OriginCLI     = Origin{kind: kindCLI}
)

// ProfileOrigin is the origin of the grants of the profile with this name.
func ProfileOrigin(name string) Origin { return Origin{kind: kindProfile, profile: name} }

func (o Origin) String() string {
	switch o.kind {
	case kindDefault:
		return "default"
	case kindTopLevel:
		return "top level"
	case kindProfile:
		return "profile " + o.profile
	case kindCLI:
		return "command line"
	}
	return "unknown"
}

// MountEntry is one configured mount, before resolution. Only the Input list
// that holds it shows which source it came from. The
// resolved Mount records this as Origin.
type MountEntry struct {
	Path string
	Mode Mode // empty means ro
}

// Input is everything that Build needs.
type Input struct {
	Prepared Prepared     // the project file values, from PrepareSources
	Start    string       // where relative --mount paths start; empty means the working directory
	CLI      []MountEntry // --mount entries
	CLIPorts []string     // --port entries
	Env      []string     // host environment, KEY=VALUE
	Masen    string       // path of the masen executable on the host

	fs fsys // tests only; nil means the real file system
}

// Mount is one resolved mount of the sandbox.
type Mount struct {
	Dest   string // absolute path inside the sandbox
	Source string // fully resolved host path; empty for a recreated symlink and for hide of a missing source
	Mode   Mode
	Origin Origin

	Dir       bool   // the source is a directory
	Symlink   string // if set, recreate Dest as a symlink to this target (default /bin and similar)
	Socket    bool   // the source is a Unix socket
	Device    bool   // the source is a device node (mode dev)
	Block     bool   // the device is a block device
	Replaced  bool   // replaces a default mount at the same path
	SelfBind  bool   // rename protection: bind Dest onto itself; Mode is the mode of the writable parent
	Hidden    bool   // from the built-in hidden /etc list
	Generated bool   // masen generates the content (/etc/ssh/ssh_config); Source is the file of the host
}

// EnvName is an env name that a source lists.
type EnvName struct {
	Name   string
	Origin Origin
}

// EnvVar is one variable of the sandbox's environment. Origin is the source
// that lists the name; it is the default for a variable that masen sets or
// passes on its own.
type EnvVar struct {
	Name, Value string
	Origin      Origin
}

// Spec is the checked result of Build.
type Spec struct {
	Home   string
	Mounts []Mount   // in order: parents before children
	Ports  []Port    // project file entries in file order, then --port entries
	Env    []EnvVar  // sorted by name
	Unset  []EnvName // listed env names that are not set on the host
	Allow  AllowList
}
