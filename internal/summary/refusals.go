package summary

import (
	"fmt"
	"io"
)

// maxRefusals is the number of distinct refusals printed.
const maxRefusals = 100

// Refusal is one refused request, with how often it happened. The caller
// maps the proxy's records into it.
type Refusal struct {
	Method, Host string
	Port         int
	Reason       string
	Count        int
}

// PrintRefusals prints the refused requests after the run: at most 100
// entries, then a count of the rest. others is the number of refusals the
// caller could not list. Nothing is printed when both are empty.
func PrintRefusals(w io.Writer, list []Refusal, others int, color bool) {
	if len(list) > maxRefusals {
		others += len(list) - maxRefusals
		list = list[:maxRefusals]
	}
	if len(list) == 0 && others <= 0 {
		return
	}
	st := style{color}
	fmt.Fprintln(w, st.bold("Refused requests:"))
	for _, r := range list {
		target := Escape(r.Host)
		if r.Port != 0 {
			target = fmt.Sprintf("%s:%d", target, r.Port)
		}
		line := fmt.Sprintf("  %s %s: %s", Escape(r.Method), target, Escape(r.Reason))
		if r.Count > 1 {
			line += fmt.Sprintf(" (x%d)", r.Count)
		}
		fmt.Fprintln(w, line)
	}
	if others > 0 {
		fmt.Fprintf(w, "  and %d more\n", others)
	}
}
