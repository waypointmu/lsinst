//go:build windows

// Package plat holds the few places where the operating systems differ for the installer: who counts as
// privileged, where the machine-wide state lives, how processes are started detached and without a window.
package plat

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

// GlobalStateBase is where the records of machine-wide installs live (%ProgramData%).
func GlobalStateBase() string {
	if p := os.Getenv("ProgramData"); p != "" {
		return p
	}
	return filepath.Join(`C:\`, "ProgramData")
}

// IsRoot reports whether the process runs elevated (an administrator's full token).
func IsRoot() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// Detach starts the command apart from this process (its own process group, no console).
func Detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS}
}

// NoWindow keeps a console program the installer runs from opening a console window of its own.
func NoWindow(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_NO_WINDOW
	cmd.SysProcAttr.HideWindow = true
}

// Windows reports whether this is Windows.
const Windows = true
