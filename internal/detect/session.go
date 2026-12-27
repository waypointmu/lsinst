package detect

type Session string

const (
	SessionConsole Session = "console"
	SessionX11     Session = "x11"
	SessionWayland Session = "wayland"
)

func HasGUI(env map[string]string) bool {
	return hasGUI(env)
}

// DisplayReachable reports whether a desktop session can actually be reached,
// not merely whether the variables are set: a stale DISPLAY over SSH is common.
func DisplayReachable(env map[string]string) bool {
	return displayReachable(env)
}
