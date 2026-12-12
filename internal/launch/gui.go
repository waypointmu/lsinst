package launch

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/waypointmu/lsinst/internal/container"
)

// graphical runs the desktop wizard and waits for it. If it cannot start, or
// dies, the user is shown why by the next best means.
func graphical(m container.Manifest, io IO, env map[string]string, args []string) int {
	unlock, ok := lock(m.App)
	if !ok {
		fmt.Fprintln(io.Stderr, "lsinst: the installer is already open")
		return 0
	}
	root, cleanup, err := container.ExtractTemp()
	if err != nil {
		unlock()
		return failure(m, io, env, "The installer could not unpack itself: "+err.Error())
	}
	stop := cleanOnSignal(cleanup)

	gui := filepath.Join(root, "__lsinst__", "lsinst-gui")
	cmd := exec.Command(gui, "--lsinst", selfPath(), "--script", filepath.Join(root, "installer.lua"))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdout = io.Stdout
	runErr := cmd.Run()
	stop()
	cleanup()
	unlock()
	if runErr == nil {
		return 0
	}
	reason := strings.TrimSpace(stderr.String())
	if reason == "" {
		reason = runErr.Error()
	}
	logLine(m.App, "graphical wizard failed: "+reason)
	return fallback(m, io, env, args, reason)
}

// fallback tries the terminal wizard in a terminal window, then an error dialog.
func fallback(m container.Manifest, io IO, env map[string]string, args []string, reason string) int {
	if argv := terminalCommand(env); argv != nil {
		self := append([]string{selfPath(), "--front", "tui"}, args...)
		cmd := exec.Command(argv[0], append(argv[1:], self...)...)
		cmd.Env = append(os.Environ(), "LSINST_NO_GUI=1")
		if err := cmd.Run(); err == nil {
			return 0
		}
	}
	return failure(m, io, env, "The graphical installer could not start:\n\n"+shorten(reason, 600)+
		"\n\nRun it from a terminal for the text installer:\n  "+selfPath()+" --front tui")
}

func failure(m container.Manifest, io IO, env map[string]string, msg string) int {
	fmt.Fprintln(io.Stderr, "lsinst: "+msg)
	logLine(m.App, msg)
	title := m.Name + " Setup"
	for _, argv := range [][]string{
		{"zenity", "--error", "--no-markup", "--title", title, "--text", msg},
		{"kdialog", "--title", title, "--error", msg},
		{"xmessage", "-center", title + "\n\n" + msg},
	} {
		if p, err := exec.LookPath(argv[0]); err == nil {
			_ = exec.Command(p, argv[1:]...).Run()
			break
		}
	}
	return 1
}

func shorten(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// terminalCommand returns how to run a program inside a terminal window.
func terminalCommand(env map[string]string) []string {
	type term struct {
		name string
		args []string
	}
	for _, t := range []term{
		{"x-terminal-emulator", []string{"-e"}},
		{"gnome-terminal", []string{"--"}},
		{"konsole", []string{"-e"}},
		{"xfce4-terminal", []string{"-x"}},
		{"mate-terminal", []string{"-x"}},
		{"lxterminal", []string{"-e"}},
		{"alacritty", []string{"-e"}},
		{"kitty", nil},
		{"xterm", []string{"-e"}},
	} {
		if p, err := exec.LookPath(t.name); err == nil {
			return append([]string{p}, t.args...)
		}
	}
	return nil
}

// lock allows one graphical installer at a time, so a second double-click does
// not open a second window.
func lock(app string) (func(), bool) {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	name := strings.NewReplacer("/", "_", " ", "_").Replace(app)
	f, err := os.OpenFile(filepath.Join(dir, "lsinst-"+name+".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return func() {}, true
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, false
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}, true
}

func logLine(app, msg string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	dir := filepath.Join(home, ".cache", "lsinst")
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	name := strings.NewReplacer("/", "_", " ", "_").Replace(app)
	f, err := os.OpenFile(filepath.Join(dir, name+".log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintln(f, msg)
}
