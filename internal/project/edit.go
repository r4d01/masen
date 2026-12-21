package project

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// Original is a project file as ReadForEdit found it. Save uses the device, inode and
// bytes to find changes that occurred meanwhile.
type Original struct {
	Path   string
	Exists bool   // false when the project file is missing
	Data   []byte // not decoded; nil when !Exists

	dev, ino uint64
}

// ReadForEdit runs the same checks as Load. It returns the bytes of the project file
// without decoding them, so that the user can edit an invalid project file. A missing
// project file is not an error: Exists is false.
func ReadForEdit(home, physicalCwd string) (Original, error) {
	return readForEdit(home, physicalCwd, os.Geteuid())
}

func readForEdit(home, physicalCwd string, uid int) (Original, error) {
	path, err := Path(home, physicalCwd)
	if err != nil {
		return Original{}, err
	}
	c, err := readChecked(home, path, uid)
	if err != nil {
		return Original{Path: path}, err
	}
	return Original{Path: path, Exists: c.exists, Data: c.data, dev: c.dev, ino: c.ino}, nil
}

// Save writes data to orig.Path. It repeats the checks and creates the missing
// ~/.config and ~/.config/masen directories (mode 0700). It never changes existing
// directories. It returns a *Conflict if the project file differs from the project file that
// ReadForEdit read.
//
// Save puts the new text in place with a temporary file. For an existing project file
// it uses an atomic rename. For a new project file it uses a link. A new project file has
// mode 0600. An existing project file keeps its permission bits.
//
// Rename can overwrite a change that occurs after the last comparison. This
// includes the time to write and sync the temporary file. For a new project file,
// Link finds a project file that another program creates and returns a *Conflict.
//
// If Save fails before it publishes the project file, it leaves nothing behind. If
// Save cannot open or sync the directory after it publishes the project file, the new
// project file is in place and Save returns a *SyncError.
func Save(home string, orig Original, data []byte) error {
	return save(home, orig, data, os.Geteuid(), nil, syncDir)
}

// save is Save with three parts that tests can replace: the owner, a function
// that runs after the comparison and before the write (tests use it to change
// the filesystem in that window), and the function that syncs the directory.
func save(home string, orig Original, data []byte, uid int, afterChecks func(), sync func(dir string) error) (err error) {
	path := orig.Path
	dir := filepath.Dir(path)

	// Check again; readChecked starts with the directory checks.
	if _, err := readChecked(home, path, uid); err != nil {
		return err
	}
	created, err := createDirs(home, dir)
	published := false
	defer func() {
		if err != nil && !published {
			for i := len(created) - 1; i >= 0; i-- {
				os.Remove(created[i])
			}
		}
	}()
	if err != nil {
		return err
	}
	// Compare with the original. This also checks the new directories.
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
	mode := os.FileMode(0o600)
	if cur.exists {
		mode = os.FileMode(cur.mode)
	}
	tmp, err := writeTemp(dir, filepath.Base(path), data, mode)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil && !published {
			os.Remove(tmp)
		}
	}()
	if err := publish(tmp, path, cur.exists); err != nil {
		return err
	}
	published = true
	if err := sync(dir); err != nil {
		return &SyncError{dir, err}
	}
	return nil
}

// createDirs makes the missing ~/.config and ~/.config/masen directories and
// returns the directories that it made, also when it fails part way.
func createDirs(home, dir string) (created []string, err error) {
	var st unix.Stat_t
	if e := unix.Stat(filepath.Clean(home), &st); e != nil {
		return nil, fmt.Errorf("%s: %w", home, e)
	}
	if st.Mode&unix.S_IFMT != unix.S_IFDIR {
		return nil, &Refusal{home, "not a directory", "set HOME to your home directory"}
	}
	for _, d := range []string{filepath.Dir(dir), dir} {
		switch e := os.Mkdir(d, 0o700); {
		case e == nil:
			created = append(created, d)
		case errors.Is(e, os.ErrExist):
		default:
			return created, fmt.Errorf("%s: %w", d, e)
		}
	}
	return created, nil
}

// writeTemp writes data to a new file in dir and syncs the file. If it fails, it
// removes the file.
func writeTemp(dir, base string, data []byte, mode os.FileMode) (name string, err error) {
	f, err := os.CreateTemp(dir, "."+base+".*")
	if err != nil {
		return "", err
	}
	name = f.Name()
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(f.Name())
		}
	}()
	if err := f.Chmod(mode); err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	if _, err := f.Write(data); err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	if err := f.Sync(); err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return name, nil
}

// publish puts tmp at path: an atomic rename over an existing project file, or a
// link. The link fails with *Conflict if a project file appeared meanwhile. If
// publish fails, the project file at path does not change and the caller removes tmp.
func publish(tmp, path string, exists bool) error {
	if exists {
		if err := os.Rename(tmp, path); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		return nil
	}
	if err := os.Link(tmp, path); err != nil {
		if errors.Is(err, os.ErrExist) {
			return &Conflict{path}
		}
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := os.Remove(tmp); err != nil {
		// Undo the link, so that a failure leaves no project file behind.
		os.Remove(path)
		return fmt.Errorf("%s: %w", tmp, err)
	}
	return nil
}

// syncDir flushes the directory entry of a published project file to disk.
func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
