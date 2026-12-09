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
