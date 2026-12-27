// Package launch is what a baked installer does when it starts: decide between
// the graphical wizard, the terminal wizard and an unattended run, and make sure
// that someone double-clicking it always sees something, even when it fails.
package launch

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/waypointmu/lsinst/internal/cli"
	"github.com/waypointmu/lsinst/internal/container"
	"github.com/waypointmu/lsinst/internal/detect"
)

type IO struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

var commands = map[string]bool{
	"run": true, "plan": true, "doctor": true, "record": true, "list": true, "check": true,
	"update": true, "uninstall": true, "inspect": true, "inspect-bundle": true,
	"session": true, "build": true, "version": true, "help": true,
}

// Run does what this executable is for: the installer it carries, or the plain lsinst command. handled is always
// true; it is kept for callers that fall back to the command line themselves.
func Run(args []string, io IO) (handled bool, code int) {
	args = normalizeArgs(args)
	reader, err := container.OpenSelf()
	if err != nil {
		fmt.Fprintf(io.Stderr, "lsinst: %v\n", err)
		return true, 1
	}
	if reader == nil {
		// the plain lsinst command: only the switches every build has
		var lf, ef *os.File
		if args, lf = takeLog(args, &io); lf != nil {
			defer lf.Close()
		}
		if args, ef = takeEventsFile(args, &io); ef != nil {
			defer ef.Close()
		}
		return true, cli.Run(args, cli.Config{Stdin: io.Stdin, Stdout: io.Stdout, Stderr: io.Stderr, Interactive: detect.IsTerminal(os.Stdin)})
	}
	defer reader.Close()
	m, err := reader.Manifest()
	if err != nil {
		fmt.Fprintf(io.Stderr, "lsinst: %v\n", err)
		return true, 1
	}
	if ok, code := relocate(args, io); ok {
		return true, code
	}
	var logFile *os.File
	if args, logFile = takeLog(args, &io); logFile != nil {
		defer logFile.Close()
	}
	var evFile *os.File
	if args, evFile = takeEventsFile(args, &io); evFile != nil {
		defer evFile.Close()
	}
	if len(args) > 0 && args[0] == "uninstall" {
		// an installer is for one app: it needs no --app to remove it
		if !hasFlag(args[1:], "--app") && m.App != "" {
			args = append(args, "--app", m.App)
		}
		return true, cli.Run(args, cli.Config{Stdin: io.Stdin, Stdout: io.Stdout, Stderr: io.Stderr, Interactive: detect.IsTerminal(os.Stdin)})
	}
	if len(args) > 0 && commands[args[0]] {
		return true, cli.Run(args, cli.Config{Stdin: io.Stdin, Stdout: io.Stdout, Stderr: io.Stderr, Interactive: detect.IsTerminal(os.Stdin)})
	}
	if len(args) > 0 {
		switch args[0] {
		case "--version", "-V":
			fmt.Fprintf(io.Stdout, "%s %s\n", m.Name, m.Version)
			return true, 0
		case "--help", "-h":
			help(io.Stdout, m)
			return true, 0
		}
	}

	env := environ()
	interactive := detect.IsTerminal(os.Stdin)
	// started from Explorer, a shortcut or the Run box: the console Windows made for it is not a terminal to talk to
	own := ownConsole()
	if own && len(args) == 0 && detect.DisplayReachable(env) && m.GUI {
		interactive = false
	}
	wantGUI := removeFlag(&args, "--gui")
	if removeFlag(&args, "--console") {
		args = append(args, "--front", "plain")
	}
	explicit := len(args) > 0
	noGUI := env["LSINST_NO_GUI"] != ""
	display := detect.DisplayReachable(env) && m.GUI && !noGUI

	switch {
	case wantGUI && !m.GUI:
		fmt.Fprintln(io.Stderr, "lsinst: this installer has no graphical wizard; use --front tui or --yes")
		return true, 1
	case wantGUI && !display:
		fmt.Fprintln(io.Stderr, "lsinst: no desktop session is reachable (DISPLAY/WAYLAND_DISPLAY); use --front tui or --yes")
		return true, 1
	case wantGUI, !explicit && !interactive && display:
		if own {
			freeConsole()
		}
		return true, graphical(m, io, env, args)
	case !explicit && !interactive:
		msg := "This installer needs a desktop or a terminal. Run it from a terminal, or add --yes for an unattended install."
		fmt.Fprintln(io.Stderr, "lsinst: "+msg)
		logLine(m.App, msg)
		return true, 1
	}
	return true, terminal(args, io)
}

// takeEventsFile removes --events-file FILE: what the run would print on stdout goes to the file, and its errors to
// FILE.err (the elevated copy of an installer has no console to print to; the one that started it follows the file).
func takeEventsFile(args []string, w *IO) ([]string, *os.File) {
	var out []string
	var path string
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--events-file" && i+1 < len(args):
			path = args[i+1]
			i++
		default:
			out = append(out, args[i])
		}
	}
	if path == "" {
		return args, nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return out, nil
	}
	if ef, err := os.OpenFile(path+".err", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
		w.Stderr = ef
	}
	w.Stdout = f
	return out, f
}

// takeLog removes --log FILE (or --log=FILE) and sends everything the installer prints to the file as well.
func takeLog(args []string, w *IO) ([]string, *os.File) {
	var out []string
	var path string
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--log" && i+1 < len(args):
			path = args[i+1]
			i++
		case strings.HasPrefix(args[i], "--log="):
			path = strings.TrimPrefix(args[i], "--log=")
		default:
			out = append(out, args[i])
		}
	}
	if path == "" {
		return args, nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintf(w.Stderr, "lsinst: cannot write the log %s: %v\n", path, err)
		return out, nil
	}
	w.Stdout = io.MultiWriter(w.Stdout, f)
	w.Stderr = io.MultiWriter(w.Stderr, f)
	return out, f
}

func hasFlag(args []string, name string) bool {
	for _, a := range args {
		if a == name || strings.HasPrefix(a, name+"=") {
			return true
		}
	}
	return false
}

func environ() map[string]string {
	env := map[string]string{}
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = v
		}
	}
	return env
}

func terminal(args []string, io IO) int {
	root, cleanup, err := container.ExtractTemp()
	if err != nil {
		fmt.Fprintf(io.Stderr, "lsinst: %v\n", err)
		return 1
	}
	defer cleanup()
	stop := cleanOnSignal(cleanup)
	defer stop()
	return cli.Run(append([]string{"run", filepath.Join(root, "installer.lua")}, args...), cli.Config{
		Stdin:       io.Stdin,
		Stdout:      io.Stdout,
		Stderr:      io.Stderr,
		Interactive: detect.IsTerminal(os.Stdin),
	})
}

// cleanOnSignal removes the extracted installer if the user interrupts it.
func cleanOnSignal(cleanup func()) func() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	done := make(chan struct{})
	go func() {
		select {
		case <-ch:
			cleanup()
			os.Exit(130)
		case <-done:
		}
	}()
	return func() {
		signal.Stop(ch)
		close(done)
	}
}

func removeFlag(args *[]string, name string) bool {
	found := false
	out := (*args)[:0]
	for _, a := range *args {
		if a == name {
			found = true
			continue
		}
		out = append(out, a)
	}
	*args = out
	return found
}

func selfPath() string {
	exe, err := os.Executable()
	if err != nil {
		return os.Args[0]
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		return resolved
	}
	return exe
}

func help(w io.Writer, m container.Manifest) {
	fmt.Fprintf(w, `%s %s installer

Usage: installer [options]

  With no options this opens the graphical wizard when started from a desktop,
  and the terminal wizard when started from a terminal. When it is already
  installed the wizard offers to update or repair it, change it, or uninstall it.

  --gui                open the graphical wizard
  --front tui|plain    terminal wizard: full screen, or one question per line
  --yes                install without asking, using the defaults and these flags:
  --scope user|global  install for you only (default) or for everyone (needs root)
  --prefix DIR         install location
  --component ID[,ID]  install these components (default: the recommended ones)
  --exclude ID[,ID]    leave these out unless another component needs them
  --opt ID=VALUE       set an installer option (repeatable)
  --add-path / --no-add-path   change PATH or leave it alone
  --source auto|bundled|fetch  use the copy in this file, or download the latest
  --offline            never use the network
  --answers FILE       read the answers above from a JSON file
  --events json        print progress as JSON lines
  --dry-run            show the plan and change nothing
  uninstall [--yes] [--scope user|global]   remove what an earlier run installed
  --version, --help
`, m.Name, m.Version)
}

func copyAll(dst io.Writer, src io.Reader) (int64, error) { return io.Copy(dst, src) }
