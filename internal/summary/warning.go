// Package summary prints masen's warning, the per-run summary of what the
// sandbox can reach, and the list of refused requests. Everything that comes
// from the sandbox or the profile is escaped before it is printed. The
// package imports only the standard library and internal/spec.
package summary

// Warning is the text printed before every run. It must equal the warning in
// docs/VISION.md (a test compares them).
const Warning = "DO NOT MOUNT SENSITIVE DATA YOU DON'T WANT TO SHARE WITH THE AGENT. DO NOT MOUNT FOLDERS WITH LINKS TO SENSITIVE DATA."
