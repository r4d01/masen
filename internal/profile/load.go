package profile

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v3"
	"golang.org/x/sys/unix"
)

const maxSize = 1 << 20

// Result is what Load returns.
type Result struct {
	Profile Profile
	Path    string // the profile file, or the expected path when !Found
	Found   bool   // false only for a missing default profile
}

// Load finds, checks and decodes a profile. name is the --profile value, or ""
// for the default project profile, which is derived from physicalCwd (see
// PhysicalCwd). A missing named profile is an error; a missing default profile
// returns the empty profile with Found false and the expected path.
func Load(home, name, physicalCwd string) (Result, error) {
	return load(home, name, physicalCwd, os.Geteuid())
}

func load(home, name, physicalCwd string, uid int) (Result, error) {
	named := name != ""
	if !named {
		name = DefaultName(physicalCwd)
	}
	path, err := Path(home, name)
	if err != nil {
		return Result{}, err
	}
	res := Result{Path: path}
	if err := checkFolders(home, uid); err != nil {
		return res, err
	}
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	switch {
	case err == nil:
	case errors.Is(err, unix.ENOENT):
		if named {
			return res, fmt.Errorf("profile %q not found: create %s", name, path)
		}
		return res, nil
	case errors.Is(err, unix.ELOOP):
		return res, &Refusal{path, "the profile is a symlink", "replace the symlink with a regular file"}
	default:
		return res, fmt.Errorf("%s: %w", path, err)
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	if err := checkFile(f, path, uid); err != nil {
		return res, err
	}
	data, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return res, fmt.Errorf("%s: %w", path, err)
	}
	if len(data) > maxSize {
		return res, &Refusal{path, fmt.Sprintf("the profile is larger than %d bytes", maxSize), "shorten the profile to 1 MiB or less"}
	}
	p, err := decode(bytes.NewReader(data))
	if err != nil {
		return res, fmt.Errorf("%s: %w", path, err)
	}
	res.Profile, res.Found = p, true
	return res, nil
}

func checkFile(f *os.File, path string, uid int) error {
	var st unix.Stat_t
	if err := unix.Fstat(int(f.Fd()), &st); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	switch {
	case st.Mode&unix.S_IFMT != unix.S_IFREG:
		return &Refusal{path, "the profile is not a regular file", "replace it with a regular file"}
	case st.Nlink != 1:
		return &Refusal{path, "the profile has more than one hardlink", "remove the extra hardlink"}
	case int(st.Uid) != uid:
		return &Refusal{path, "the profile is not owned by you", "chown $USER " + path}
	case st.Mode&0o022 != 0:
		return &Refusal{path, "the profile is writable by group or others", "chmod go-w " + path}
	}
	return nil
}

// checkFolders checks ~/.config/masen, ~/.config and $HOME. Missing folders are
// skipped. Symlinked folders are followed and the target is checked; the
// overlap check catches symlinks that lead into writable places.
func checkFolders(home string, uid int) error {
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
			return &Refusal{d, "not a folder", "remove it and create a folder"}
		case int(st.Uid) != uid:
			return &Refusal{d, "the folder is not owned by you", "chown $USER " + d}
		case st.Mode&0o022 != 0:
			return &Refusal{d, "the folder is writable by group or others", "chmod go-w " + d}
		}
	}
	return nil
}

func decode(r io.Reader) (Profile, error) {
	dec := yaml.NewDecoder(r)
	dec.KnownFields(true)
	var p Profile
	if err := dec.Decode(&p); err != nil && !errors.Is(err, io.EOF) {
		return Profile{}, err
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return Profile{}, err
		}
		return Profile{}, errors.New("the profile must contain exactly one YAML document")
	}
	if err := p.validate(); err != nil {
		return Profile{}, err
	}
	return p, nil
}
