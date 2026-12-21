package project

import "fmt"

// Refusal is an error that names the path and the fix.
type Refusal struct {
	Path    string
	Problem string
	Fix     string
}

func (r *Refusal) Error() string {
	return fmt.Sprintf("%s: %s. Fix: %s", r.Path, r.Problem, r.Fix)
}

// Conflict is the error that Save returns when the project file changed after
// ReadForEdit.
type Conflict struct {
	Path string
}

func (c *Conflict) Error() string {
	return fmt.Sprintf("%s changed since it was opened for editing", c.Path)
}

// SyncError is the error that Save returns when the new project file is in place, but
// Save could not open or sync its directory. The project file can be lost after a crash.
type SyncError struct {
	Dir string
	Err error
}

func (e *SyncError) Error() string { return fmt.Sprintf("%s: %v", e.Dir, e.Err) }

func (e *SyncError) Unwrap() error { return e.Err }
