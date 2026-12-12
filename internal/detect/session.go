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

// DisplayReachable reports whether a desktop session can actually be reached,
// not merely whether the variables are set: a stale DISPLAY over SSH is common.
func DisplayReachable(env map[string]string) bool {
	if wl := env["WAYLAND_DISPLAY"]; wl != "" {
		dir := env["XDG_RUNTIME_DIR"]
		if strings.HasPrefix(wl, "/") {
			return fileExists(wl)
		}
		if dir != "" && fileExists(dir+"/"+wl) {
			return true
		}
	}
	d := env["DISPLAY"]
	if d == "" {
		return false
	}
	host, rest, _ := strings.Cut(d, ":")
	if host != "" && host != "unix" {
		return true
	}
	num := strings.SplitN(rest, ".", 2)[0]
	return fileExists("/tmp/.X11-unix/X" + num)
}
