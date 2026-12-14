package summary

import (
	"fmt"
	"io"
)

const (
	// maxRefusals is the number of proxy entries printed.
	maxRefusals = 100
	// droppedReason describes the forwarder's dropped connections.
	droppedReason = "inbound connection dropped (over 256 open at once)"
	// controlReason describes the control channel's refusals.
	controlReason = "connection from the sandbox refused (invalid descriptor or over 256 open connections)"
)

// Refusal is one refused request, with how often it happened. The caller
// maps the proxy's records into it.
type Refusal struct {
	Method, Host string
	Port         int
	Reason       string
	Count        int
}

// Refusals is everything refused during a run.
type Refusals struct {
	// List holds the refused proxy requests, in order. Each Count is at least 1.
	List []Refusal
	// Others is the number of requests refused but not in List.
	Others int
	// Control is the number of connections the control channel refused.
	Control int
	// Dropped is the number of inbound connections to exposed ports that the
	// forwarder dropped because 256 were already open.
	Dropped int
}

// PrintRefusals prints the refused requests after the run: the first 100
// entries of r.List, then the exposed ports' entry when connections were
// dropped, then the control channel's entry when it refused anything, then a count of the other requests (r.Others plus the entries cut
// from r.List). The exposed ports' and control entries are never cut and never counted. Nothing is
// printed when r is empty.
func PrintRefusals(w io.Writer, r Refusals, color bool) {
	list, others := r.List, r.Others
	if len(list) > maxRefusals {
		for _, cut := range list[maxRefusals:] {
			others += cut.Count
		}
		list = list[:maxRefusals]
	}
	if len(list) == 0 && others <= 0 && r.Control <= 0 && r.Dropped <= 0 {
		return
	}
	st := style{color}
	fmt.Fprintln(w, st.bold("Refused requests:"))
	for _, e := range list {
		target := Escape(e.Host)
		if e.Port != 0 {
			target = fmt.Sprintf("%s:%d", target, e.Port)
		}
		printEntry(w, fmt.Sprintf("%s %s", Escape(e.Method), target), Escape(e.Reason), e.Count)
	}
	if r.Dropped > 0 {
		printEntry(w, "- exposed ports", droppedReason, r.Dropped)
	}
	if r.Control > 0 {
		printEntry(w, "- control channel", controlReason, r.Control)
	}
	if others > 0 {
		fmt.Fprintf(w, "  and %d more\n", others)
	}
}

func printEntry(w io.Writer, what, reason string, count int) {
	line := fmt.Sprintf("  %s: %s", what, reason)
	if count > 1 {
		line += fmt.Sprintf(" (x%d)", count)
	}
	fmt.Fprintln(w, line)
}
