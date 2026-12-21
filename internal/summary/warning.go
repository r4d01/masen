// Package summary prints the warning of masen, the summary of what the sandbox
// can reach for each run, and the list of refused requests. It escapes
// everything that comes from the sandbox or the project file before it prints it.
// The package imports only the standard library and internal/spec.
package summary

// Warning is the text that masen prints before each run. The README quotes it,
// so change both together.
const Warning = "DO NOT MOUNT SENSITIVE DATA YOU DON'T WANT TO SHARE WITH THE AGENT. DO NOT MOUNT DIRECTORIES WITH LINKS TO SENSITIVE DATA."
