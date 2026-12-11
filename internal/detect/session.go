package detect

import "strings"

type Session string

const (
	SessionConsole Session = "console"
	SessionX11     Session = "x11"
	SessionWayland Session = "wayland"
)

func SessionKind(env map[string]string) Session {
	if env["WAYLAND_DISPLAY"] != "" || strings.EqualFold(env["XDG_SESSION_TYPE"], "wayland") {
		return SessionWayland
	}
	if env["DISPLAY"] != "" || strings.EqualFold(env["XDG_SESSION_TYPE"], "x11") {
		return SessionX11
	}
	return SessionConsole
}

func HasGUI(env map[string]string) bool {
	return SessionKind(env) != SessionConsole
}
