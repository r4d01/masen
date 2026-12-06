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
