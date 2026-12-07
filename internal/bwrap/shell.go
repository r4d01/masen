package bwrap

import (
	"strings"
)

// arity is the number of arguments after each bubblewrap option masen emits.
var arity = map[string]int{
	"--unshare-all": 0, "--die-with-parent": 0, "--new-session": 0, "--clearenv": 0,
	"--setenv": 2, "--symlink": 2, "--ro-bind": 2, "--bind": 2,
	"--ro-bind-data": 2, "--bind-data": 2,
	"--tmpfs": 1, "--dev": 1, "--proc": 1, "--chdir": 1, "--remount-ro": 1,
	"--overlay-src": 1, "--tmp-overlay": 1,
}

// Shell prints argv, as returned by Args, as one shell command line starting
// with bwrap. Data descriptor numbers are shown as <fd N>.
func Shell(argv []string) string {
	out := []string{"bwrap"}
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		n, isOpt := arity[arg]
		if !isOpt {
			// The command starts here; every word is data.
			for _, w := range argv[i:] {
				out = append(out, quote(w))
			}
			break
		}
		out = append(out, arg)
		for k := 1; k <= n && i+k < len(argv); k++ {
			w := argv[i+k]
			if k == 1 && (arg == "--bind-data" || arg == "--ro-bind-data") {
				out = append(out, "<fd "+w+">")
				continue
			}
			out = append(out, quote(w))
		}
		i += n
	}
	return strings.Join(out, " ")
}

// quote makes one word safe for a POSIX shell. Control characters stay inside
// single quotes as they are, so the caller should not rely on the output
// for display of hostile names; the summary escapes those.
func quote(s string) string {
	if s == "" {
		return "''"
	}
	safe := true
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_@%+=:,./-", r)) {
			safe = false
			break
		}
	}
	if safe {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
