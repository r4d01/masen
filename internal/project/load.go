package project

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
	"golang.org/x/sys/unix"
)

const maxSize = 1 << 20

// Result is what Load returns.
type Result struct {
	File  File
	Path  string // the project file, or the expected path when !Found
	Found bool   // false when the directory has no project file
}

// Load finds, checks and decodes the project file of physicalCwd (see PhysicalCwd).
// If the project file is missing, Load returns the empty project file with Found false and
// the expected path.
func Load(home, physicalCwd string, host Host) (Result, error) {
	return load(home, physicalCwd, os.Geteuid(), host)
}

func load(home, physicalCwd string, uid int, host Host) (Result, error) {
	path, err := Path(home, physicalCwd)
	if err != nil {
		return Result{}, err
	}
	res := Result{Path: path}
	c, err := readChecked(home, path, uid)
	if err != nil {
		return res, err
	}
	if !c.exists {
		return res, nil
	}
	p, err := Parse(c.data, host.Variables(physicalCwd))
	if err != nil {
		return res, fmt.Errorf("%s: %w", path, err)
	}
	res.File, res.Found = p, true
	return res, nil
}

// checked is what readChecked returns: the bytes of the project file, a flag that
// shows if the project file exists, and the device and inode of the descriptor that
// openChecked opened.
type checked struct {
	data     []byte
	exists   bool
	dev, ino uint64
	mode     uint32 // permission bits of the file (fstat Mode & 0777)
}

// readChecked opens a project file with openChecked and reads it with readOpened.
// Load and Save use it, and so does ReadForEdit. A missing file is not an error:
// the caller decides what it means.
func readChecked(home, path string, uid int) (checked, error) {
	f, c, err := openChecked(home, path, uid)
	if err != nil || f == nil {
		return checked{}, err
	}
	defer f.Close()
	c.data, err = readOpened(f, path)
	if err != nil {
		return checked{}, err
	}
	return c, nil
}

// openChecked is the only function that opens a project file. In order, it:
//
//  1. checks the directories up to $HOME;
//  2. runs Lstat on the path. A missing file gives a nil file and exists false.
//     A symlink is refused. Any other type than a regular file (FIFO, socket,
//     device, directory) is refused and not opened, because a FIFO with no
//     writer blocks on open;
//  3. opens the path with O_NOFOLLOW|O_NONBLOCK|O_NOCTTY|O_CLOEXEC, so that a
//     path changed to a FIFO or symlink after Lstat cannot block or be
//     followed;
//  4. runs fstat on the descriptor. It must be a regular file with the device
//     and inode from Lstat, or the project file "changed while being checked";
//  5. applies the hardlink, owner and mode checks to the fstat result;
//  6. clears O_NONBLOCK.
//
// The caller closes the file. The result has no data.
func openChecked(home, path string, uid int) (*os.File, checked, error) {
	if err := checkDirs(home, uid); err != nil {
		return nil, checked{}, err
	}
	var lst unix.Stat_t
	if err := unix.Lstat(path, &lst); err != nil {
		if errors.Is(err, unix.ENOENT) {
			return nil, checked{}, nil
		}
		return nil, checked{}, fmt.Errorf("%s: %w", path, err)
	}
	switch lst.Mode & unix.S_IFMT {
	case unix.S_IFREG:
	case unix.S_IFLNK:
		return nil, checked{}, errSymlink(path)
	default:
		return nil, checked{}, errNotRegular(path)
	}
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	switch {
	case err == nil:
	case errors.Is(err, unix.ELOOP):
		return nil, checked{}, errSymlink(path)
	case errors.Is(err, unix.ENOENT):
		return nil, checked{}, errChanged(path)
	default:
		return nil, checked{}, fmt.Errorf("%s: %w", path, err)
	}
	f := os.NewFile(uintptr(fd), path)
	c, err := checkOpened(fd, &lst, path, uid)
	if err != nil {
		f.Close()
		return nil, checked{}, err
	}
	return f, c, nil
}

// checkOpened runs steps 4 to 6 of openChecked on the descriptor.
func checkOpened(fd int, lst *unix.Stat_t, path string, uid int) (checked, error) {
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return checked{}, fmt.Errorf("%s: %w", path, err)
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG || st.Dev != lst.Dev || st.Ino != lst.Ino {
		return checked{}, errChanged(path)
	}
	if err := checkFile(&st, path, uid); err != nil {
		return checked{}, err
	}
	flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFL, 0)
	if err == nil {
		_, err = unix.FcntlInt(uintptr(fd), unix.F_SETFL, flags&^unix.O_NONBLOCK)
	}
	if err != nil {
		return checked{}, fmt.Errorf("%s: %w", path, err)
	}
	return checked{exists: true, dev: uint64(st.Dev), ino: uint64(st.Ino), mode: uint32(st.Mode) & 0o777}, nil
}

// readOpened reads a file that openChecked opened, through the 1 MiB limit.
func readOpened(f *os.File, path string) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(data) > maxSize {
		return nil, &Refusal{path, errTooLargeProblem, errTooLargeFix}
	}
	return data, nil
}

var (
	errTooLargeProblem = fmt.Sprintf("the project file is larger than %d bytes", maxSize)
	errTooLargeFix     = "shorten the project file to 1 MiB or less"
)

// CheckSize returns the error for a text that is over the size limit of a
// project file, or nil.
func CheckSize(data []byte) error {
	if len(data) > maxSize {
		return fmt.Errorf("%s. Fix: %s", errTooLargeProblem, errTooLargeFix)
	}
	return nil
}

// Host is what the variables take from the host: the numeric user id and
// WAYLAND_DISPLAY (empty when not set).
type Host struct {
	UserID         int
	WaylandDisplay string
}

// Variables returns the values of the variables for the working directory physicalCwd.
func (h Host) Variables(physicalCwd string) Variables {
	return Variables{WorkingDir: physicalCwd, UserID: h.UserID, WaylandDisplay: h.WaylandDisplay}
}

// Parse applies the size limit, the strict decoding, the expansion of the
// variables and the validation to the text of a project file. Load calls it after it
// reads the file. hostrun calls it for edited text. Its errors do not name the
// file.
func Parse(data []byte, vars Variables) (File, error) {
	if err := CheckSize(data); err != nil {
		return File{}, err
	}
	p, err := decode(bytes.NewReader(data))
	if err != nil {
		return File{}, err
	}
	// An empty file and a file with only comments have no document node, and
	// nothing to check.
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return File{}, err
	}
	if len(doc.Content) > 0 {
		root := doc.Content[0]
		if err := p.checkUse(root); err != nil {
			return File{}, err
		}
		if err := expandProject(&p, root, vars); err != nil {
			return File{}, err
		}
	}
	if err := p.validate(); err != nil {
		return File{}, err
	}
	return p, nil
}

func errSymlink(path string) error {
	return &Refusal{path, "the project file is a symlink", "replace the symlink with a regular file"}
}

func errNotRegular(path string) error {
	return &Refusal{path, "the project file is not a regular file", "replace it with a regular file"}
}

func errChanged(path string) error {
	return &Refusal{path, "the project file changed while being checked", "check the file and run masen again"}
}

// checkFile applies the hardlink, owner and mode checks to the fstat result of
// the opened project file.
func checkFile(st *unix.Stat_t, path string, uid int) error {
	switch {
	case st.Mode&unix.S_IFMT != unix.S_IFREG:
		return errNotRegular(path)
	case st.Nlink != 1:
		return &Refusal{path, "the project file has more than one hardlink", "remove the extra hardlink"}
	case int(st.Uid) != uid:
		return &Refusal{path, "the project file is not owned by you", "chown $USER " + path}
	case st.Mode&0o022 != 0:
		return &Refusal{path, "the project file is writable by group or others", "chmod go-w " + path}
	}
	return nil
}

// checkDirs checks ~/.config/masen, ~/.config and $HOME. It skips missing
// directories. It follows symlinked directories and checks the target. The overlap check
// finds symlinks that lead into writable places.
func checkDirs(home string, uid int) error {
	dir, err := Dir(home)
	if err != nil {
		return err
	}
	for _, d := range []string{dir, filepath.Dir(dir), filepath.Clean(home)} {
		var st unix.Stat_t
		if err := unix.Stat(d, &st); err != nil {
			if errors.Is(err, unix.ENOENT) {
				continue
			}
			return fmt.Errorf("%s: %w", d, err)
		}
		switch {
		case st.Mode&unix.S_IFMT != unix.S_IFDIR:
			return &Refusal{d, "not a directory", "remove it and create a directory"}
		case int(st.Uid) != uid:
			return &Refusal{d, "the directory is not owned by you", "chown $USER " + d}
		case st.Mode&0o022 != 0:
			return &Refusal{d, "the directory is writable by group or others", "chmod go-w " + d}
		}
	}
	return nil
}

func decode(r io.Reader) (File, error) {
	dec := yaml.NewDecoder(r)
	dec.KnownFields(true)
	var p File
	if err := dec.Decode(&p); err != nil && !errors.Is(err, io.EOF) {
		// Report only the first issue. The decoder joins all issues with
		// newlines, and one line is easier to read.
		var issues *yaml.TypeError
		if errors.As(err, &issues) && len(issues.Errors) > 0 {
			first := issues.Errors[0]
			if head, ok := strings.CutSuffix(first, " not found in type project.File"); ok {
				if line, field, ok := strings.Cut(head, ": field "); ok {
					return File{}, fmt.Errorf("%s: unknown project file field %q", line, field)
				}
			}
			return File{}, errors.New(first)
		}
		return File{}, err
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return File{}, err
		}
		return File{}, errors.New("the project file must contain exactly one YAML document")
	}
	return p, nil
}
