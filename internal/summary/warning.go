// Package summary prints the warning of masen, the summary of what the sandbox
// can reach for each run, and the list of refused requests. It escapes
// everything that comes from the sandbox or the project file before it prints it.
// The package imports only the standard library and internal/spec.
package summary

// Warning is the text that masen prints before each run. The README and the
// example in manual/usage.md quote it, and a test compares them with it, so
// change all three together.
const Warning = "Do not mount sensitive data that the program must not read. Do not mount directories with links to such data."
