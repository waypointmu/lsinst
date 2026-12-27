//go:build !windows

package launch

// On Linux the installer is started from a file manager with no stdin and from a terminal with one; nothing else to do.

func normalizeArgs(args []string) []string { return args }

func ownConsole() bool { return false }

func freeConsole() {}

func relocate(args []string, io IO) (bool, int) { return false, 0 }

func messageBox(title, msg string) bool { return false }
