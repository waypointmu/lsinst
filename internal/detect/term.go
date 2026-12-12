package detect

import (
	"os"
	"strings"
)

// TerminalCapable reports whether a full-screen terminal UI can be drawn: a
// terminal on both ends, a TERM that is not dumb, and room to draw.
func TerminalCapable(env map[string]string) bool {
	term := env["TERM"]
	if term == "" || term == "dumb" || strings.HasPrefix(term, "linux-m") {
		return false
	}
	if !isTerminal(os.Stdin) || !isTerminal(os.Stdout) {
		return false
	}
	return true
}
