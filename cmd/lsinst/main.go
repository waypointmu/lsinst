package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/waypointmu/lsinst/internal/cli"
	"github.com/waypointmu/lsinst/internal/container"
	"github.com/waypointmu/lsinst/internal/detect"
)

func main() {
	if handled, code := runContainer(os.Args[1:]); handled {
		os.Exit(code)
	}
	os.Exit(cli.Run(os.Args[1:], cli.Config{
		Stdin:       os.Stdin,
		Stdout:      os.Stdout,
		Stderr:      os.Stderr,
		Interactive: detect.IsTerminal(os.Stdin),
	}))
}

func runContainer(args []string) (bool, int) {
	reader, err := container.OpenSelf()
	if err != nil {
		fmt.Fprintf(os.Stderr, "lsinst: %v\n", err)
		return true, 1
	}
	if reader == nil {
		return false, 0
	}
	defer reader.Close()
	if len(args) > 0 && isCommand(args[0]) {
		return false, 0
	}
	if len(args) > 0 && (args[0] == "--help" || args[0] == "-h") {
		m, err := reader.Manifest()
		if err != nil {
			fmt.Fprintf(os.Stderr, "lsinst: %v\n", err)
			return true, 1
		}
		fmt.Printf("%s %s installer\n\n", m.Name, m.Version)
		fmt.Println("Usage: installer [--gui|--console] [installer options]")
		fmt.Println("  --gui       open the graphical wizard")
		fmt.Println("  --console   use the terminal wizard")
		fmt.Println("  --yes       install with defaults without prompts")
		return true, 0
	}
	if len(args) > 0 && args[0] == "--version" {
		m, err := reader.Manifest()
		if err != nil {
			fmt.Fprintf(os.Stderr, "lsinst: %v\n", err)
			return true, 1
		}
		fmt.Printf("%s %s\n", m.Name, m.Version)
		return true, 0
	}

	m, err := reader.Manifest()
	if err != nil {
		fmt.Fprintf(os.Stderr, "lsinst: %v\n", err)
		return true, 1
	}
	forceGUI := removeFlag(&args, "--gui")
	forceConsole := removeFlag(&args, "--console")
	front := frontChoice(args)
	if front == "gui" {
		forceGUI = true
	}
	if front == "console" || front == "silent" || hasArg(args, "--yes") || hasArg(args, "-y") {
		forceConsole = true
	}
	gui := forceGUI
	if !forceGUI && !forceConsole && len(args) == 0 && hasDisplay() {
		gui = m.GUI
	}
	if gui && !m.GUI {
		gui = false
	}
	if gui {
		root, cleanup, err := container.ExtractTemp()
		if err != nil {
			fmt.Fprintf(os.Stderr, "lsinst: %v\n", err)
			return true, 1
		}
		guiPath := filepath.Join(root, "__lsinst__", "lsinst-gui")
		if _, err := os.Stat(guiPath); err != nil {
			cleanup()
			fmt.Fprintln(os.Stderr, "lsinst: this bundle has no graphical installer; use --console")
			return true, 1
		}
		script := filepath.Join(root, "installer.lua")
		cmd := exec.Command(guiPath, "--lsinst", selfPath(), "--script", script, "--cleanup", root)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			cleanup()
			fmt.Fprintf(os.Stderr, "lsinst: %v\n", err)
			return true, 1
		}
		return true, 0
	}

	root, cleanup, err := container.ExtractTemp()
	if err != nil {
		fmt.Fprintf(os.Stderr, "lsinst: %v\n", err)
		return true, 1
	}
	defer cleanup()
	os.Setenv("LSINST_BUNDLE_ROOT", root)
	installArgs := append([]string{"run", filepath.Join(root, "installer.lua")}, args...)
	code := cli.Run(installArgs, cli.Config{
		Stdin:       os.Stdin,
		Stdout:      os.Stdout,
		Stderr:      os.Stderr,
		Interactive: detect.IsTerminal(os.Stdin),
	})
	return true, code
}

func selfPath() string {
	exe, err := os.Executable()
	if err != nil {
		return os.Args[0]
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return exe
	}
	return exe
}

func isCommand(s string) bool {
	switch s {
	case "run", "plan", "doctor", "record", "list", "check", "update", "uninstall", "inspect", "inspect-bundle", "build", "version", "help":
		return true
	}
	return false
}

func frontChoice(args []string) string {
	for i, arg := range args {
		if arg == "--front" && i+1 < len(args) {
			return args[i+1]
		}
		if strings.HasPrefix(arg, "--front=") {
			return strings.TrimPrefix(arg, "--front=")
		}
	}
	return ""
}

func hasArg(args []string, name string) bool {
	for _, arg := range args {
		if arg == name || strings.HasPrefix(arg, name+"=") {
			return true
		}
	}
	return false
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

func hasDisplay() bool {
	return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "" ||
		strings.TrimSpace(os.Getenv("XDG_SESSION_TYPE")) == "wayland"
}
