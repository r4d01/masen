package profile

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// Original is a profile as ReadForEdit found it. Save uses the device, inode
// and bytes to detect changes made meanwhile.
type Original struct {
	Path   string
	Exists bool   // false when the profile file is missing
	Data   []byte // undecoded; nil when !Exists

	dev, ino uint64
	mode     uint32
}

// ReadForEdit runs the same checks as Load and returns the bytes of the
// profile without decoding them, so an invalid profile can be edited. name is
// the --profile value, or "" for the current folder's profile. A missing
// profile (named or not) is not an error: Exists is false.
func ReadForEdit(home, name, physicalCwd string) (Original, error) {
	return readForEdit(home, name, physicalCwd, os.Geteuid())
}

func readForEdit(home, name, physicalCwd string, uid int) (Original, error) {
	if name == "" {
		name = DefaultName(physicalCwd)
	}
	path, err := Path(home, name)
	if err != nil {
		return Original{}, err
	}
	c, err := readChecked(home, path, uid)
	if err != nil {
		return Original{Path: path}, err
	}
	return Original{Path: path, Exists: c.exists, Data: c.data, dev: c.dev, ino: c.ino, mode: c.mode}, nil
}

// Save writes data to orig.Path. It repeats the checks, creates missing
// ~/.config and ~/.config/masen (mode 0700, never touching existing folders),
// returns a *Conflict if the profile changed since ReadForEdit, and puts the
// new text in place with a temporary file and an atomic rename (existing
// profile) or link (new profile). A new profile has mode 0600; an existing one
// keeps its permission bits. On failure nothing is left behind.
func Save(home string, orig Original, data []byte) error {
	return save(home, orig, data, os.Geteuid(), nil)
}

// save is Save with an injectable owner and a function that runs after the
// checks and before the file is written, which tests use to change the
// filesystem in that window.
func save(home string, orig Original, data []byte, uid int, afterChecks func()) (err error) {
	path := orig.Path
	// 1. The checks again, before anything is created.
	if _, err := readChecked(home, path, uid); err != nil {
		return err
	}
	// 2. Folders.
	var created []string
	defer func() {
		if err != nil {
			for i := len(created) - 1; i >= 0; i-- {
				os.Remove(created[i])
			}
		}
	}()
	var st unix.Stat_t
	if e := unix.Stat(filepath.Clean(home), &st); e != nil {
		return fmt.Errorf("%s: %w", home, e)
	}
	if st.Mode&unix.S_IFMT != unix.S_IFDIR {
		return &Refusal{home, "not a folder", "set HOME to your home folder"}
	}
	dir := filepath.Dir(path)
	for _, d := range []string{filepath.Dir(dir), dir} {
		switch e := os.Mkdir(d, 0o700); {
		case e == nil:
			created = append(created, d)
		case errors.Is(e, os.ErrExist):
		default:
			return fmt.Errorf("%s: %w", d, e)
		}
	}
	if err := checkFolders(home, uid); err != nil {
		return err
	}
	// 3. Unchanged since ReadForEdit.
	cur, err := readChecked(home, path, uid)
	if err != nil {
		return err
	}
	if cur.exists != orig.Exists || (cur.exists && (cur.dev != orig.dev || cur.ino != orig.ino || !bytes.Equal(cur.data, orig.Data))) {
		return &Conflict{path}
	}
	if afterChecks != nil {
		afterChecks()
	}
	// 4. Write a new file next to it.
	mode := os.FileMode(0o600)
	if cur.exists {
		mode = os.FileMode(cur.mode)
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			os.Remove(tmp)
		}
	}()
	if err := f.Chmod(mode); err != nil {
		f.Close()
		return fmt.Errorf("%s: %w", tmp, err)
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return fmt.Errorf("%s: %w", tmp, err)
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return fmt.Errorf("%s: %w", tmp, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("%s: %w", tmp, err)
	}
	// 5. Put it in place.
	if cur.exists {
		if err := os.Rename(tmp, path); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	} else {
		if err := os.Link(tmp, path); err != nil {
			if errors.Is(err, os.ErrExist) {
				return &Conflict{path}
			}
			return fmt.Errorf("%s: %w", path, err)
		}
		if err := os.Remove(tmp); err != nil {
			// The profile is in place; the temporary name is the leftover.
			os.Remove(path)
			return fmt.Errorf("%s: %w", tmp, err)
		}
	}
	d, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("%s: %w", dir, err)
	}
	defer d.Close()
	if err := d.Sync(); err != nil {
		return fmt.Errorf("%s: %w", dir, err)
	}
	return nil
}
