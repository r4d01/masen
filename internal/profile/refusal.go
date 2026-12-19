package profile

import "fmt"

// Refusal is a refusal that names the path and the fix.
type Refusal struct {
	Path    string
	Problem string
	Fix     string
}

func (r *Refusal) Error() string {
	return fmt.Sprintf("%s: %s. Fix: %s", r.Path, r.Problem, r.Fix)
}

// Conflict is returned by Save when the profile changed since ReadForEdit.
type Conflict struct {
	Path string
}

func (c *Conflict) Error() string {
	return fmt.Sprintf("%s changed since it was opened for editing", c.Path)
}

// SyncError is returned by Save when the new profile is in place but opening or
// syncing its folder failed, so it may not survive a crash.
type SyncError struct {
	Dir string
	Err error
}

func (e *SyncError) Error() string { return fmt.Sprintf("%s: %v", e.Dir, e.Err) }

func (e *SyncError) Unwrap() error { return e.Err }
