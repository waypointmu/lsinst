//go:build !windows

// Package plat holds the few places where the operating systems differ for the installer: who counts as
// privileged, where the machine-wide state lives, how processes are started detached and without a window.
package plat

import (
	"os"
	"os/exec"
	"syscall"
)

// GlobalStateBase is where the records of machine-wide installs live.
func GlobalStateBase() string { return "/var/lib" }

// IsRoot reports whether the process may change the whole machine (root).
func IsRoot() bool { return os.Geteuid() == 0 }

// Detach makes the command a session of its own.
func Detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// NoWindow does nothing here; on Windows it keeps a console window from flashing up.
func NoWindow(cmd *exec.Cmd) {}

// Windows reports whether this is Windows.
const Windows = false
