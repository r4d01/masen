package summary

// UseColor reports whether to use colour for output: stderr must be a terminal
// and NO_COLOR must be unset or empty. The caller checks the terminal, so this
// package has no terminal code.
func UseColor(isTerminal bool, noColor string) bool {
	return isTerminal && noColor == ""
}

type style struct{ On bool }

func (s style) wrap(code, text string) string {
	if !s.On {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (s style) bold(t string) string   { return s.wrap("1", t) }
func (s style) red(t string) string    { return s.wrap("1;31", t) }
func (s style) yellow(t string) string { return s.wrap("1;33", t) }
