//go:build !windows

package detect

import "strings"

func SessionKind(env map[string]string) Session {
	if env["WAYLAND_DISPLAY"] != "" || strings.EqualFold(env["XDG_SESSION_TYPE"], "wayland") {
		return SessionWayland
	}
	if env["DISPLAY"] != "" || strings.EqualFold(env["XDG_SESSION_TYPE"], "x11") {
		return SessionX11
	}
	return SessionConsole
}

func hasGUI(env map[string]string) bool {
	return SessionKind(env) != SessionConsole
}

func displayReachable(env map[string]string) bool {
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
