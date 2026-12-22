package summary

import (
	"fmt"
	"io"

	"github.com/r4d01/masen/internal/escape"
)

const (
	// maxRefusals is the number of proxy entries that masen prints.
	maxRefusals = 100
	// droppedReason describes the dropped connections of the forwarder.
	droppedReason = "inbound connection dropped (over 256 open at once)"
	// controlReason describes the refusals of the control channel.
	controlReason = "connection from the sandbox refused (invalid descriptor or over 256 open connections)"
)

// Refusal is one refused request, with the number of times it happened. The
// caller maps the records of the proxy into it.
type Refusal struct {
	Method, Host string
	Port         int
	Reason       string
	Count        int
}

// Refusals is everything that masen refused during a run.
type Refusals struct {
	// List holds the refused proxy requests, in order. Each Count is at least 1.
	List []Refusal
	// Others is the number of refused requests that are not in List.
	Others int
	// Control is the number of connections that the control channel refused.
	Control int
	// Dropped is the number of inbound connections to exposed ports that the
	// forwarder dropped because 256 were already open.
	Dropped int
}

// PrintRefusals prints the refused requests after the run. It prints the first
// 100 entries of r.List. Then it prints the entry for the exposed ports, if
// connections were dropped. Then it prints the control entry, if the control
// channel refused anything. Then it prints a count of the other requests
// (r.Others plus the entries that it cut from r.List). It never cuts or counts
// the entries for the exposed ports and the control channel. It prints nothing
// when r is empty.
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
		target := escape.String(e.Host)
		if e.Port != 0 {
			target = fmt.Sprintf("%s:%d", target, e.Port)
		}
		printEntry(w, fmt.Sprintf("%s %s", escape.String(e.Method), target), escape.String(e.Reason), e.Count)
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
