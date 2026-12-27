//go:build windows

package launch

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waypointmu/lsinst/internal/plat"
)

// normalizeArgs turns the switches Windows installers are run with into the flags the runtime has:
//
//	/S /SILENT /VERYSILENT /QUIET /Q   --yes
//	/D=DIR  /DIR=DIR                   --prefix DIR   (NSIS and Inno spellings)
//	/ALLUSERS                          --scope global
//	/CURRENTUSER                       --scope user
//	/LOG=FILE  /LOG FILE               --log FILE
//	/?  /H                             --help
//
// Anything else passes through; only these exact spellings are touched, so a path argument is left alone.
func normalizeArgs(args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		up := strings.ToUpper(a)
		switch {
		case up == "/S" || up == "/SILENT" || up == "/VERYSILENT" || up == "/QUIET" || up == "/Q" || up == "/PASSIVE":
			out = append(out, "--yes")
		case strings.HasPrefix(up, "/D=") || strings.HasPrefix(up, "/DIR="):
			out = append(out, "--prefix", strings.Trim(a[strings.IndexByte(a, '=')+1:], `"`))
		case up == "/ALLUSERS":
			out = append(out, "--scope", "global")
		case up == "/CURRENTUSER":
			out = append(out, "--scope", "user")
		case strings.HasPrefix(up, "/LOG="):
			out = append(out, "--log", strings.Trim(a[5:], `"`))
		case up == "/LOG" && i+1 < len(args):
			out = append(out, "--log", args[i+1])
			i++
		case up == "/?" || up == "/H":
			out = append(out, "--help")
		default:
			out = append(out, a)
		}
	}
	return out
}

var (
	kernel32                = windows.NewLazySystemDLL("kernel32.dll")
	procGetConsoleProcList  = kernel32.NewProc("GetConsoleProcessList")
	procFreeConsole         = kernel32.NewProc("FreeConsole")
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procMessageBox          = user32.NewProc("MessageBoxW")
)

// ownConsole reports whether the console this process is on was made for it: it was started from Explorer, a
// shortcut or the Run box, not from a command prompt (where the shell is on the console as well).
func ownConsole() bool {
	var pids [4]uint32
	n, _, _ := procGetConsoleProcList.Call(uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids)))
	return n == 1
}

func freeConsole() { procFreeConsole.Call() }

// messageBox shows an error dialog; the installer may have no console at all.
func messageBox(title, msg string) bool {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(msg)
	r, _, _ := procMessageBox.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x10 /* MB_ICONERROR */)
	return r != 0
}

// relocate runs the installer from a copy in the temp folder when it is the copy kept in the install folder
// (uninstall.exe, the one Add/Remove Programs starts): a running program cannot delete itself, and an update or an
// uninstall removes that very file. The copy runs with the same arguments and its exit code is returned; it is
// deleted a moment after it ends.
func relocate(args []string, io IO) (bool, int) {
	exe := selfPath()
	if !strings.EqualFold(filepath.Base(exe), "uninstall.exe") || os.Getenv("LSINST_RELOCATED") != "" {
		return false, 0
	}
	tmp, err := os.CreateTemp("", "lsinst-setup-*.exe")
	if err != nil {
		return false, 0
	}
	name := tmp.Name()
	src, err := os.Open(exe)
	if err != nil {
		tmp.Close()
		os.Remove(name)
		return false, 0
	}
	_, cerr := copyAll(tmp, src)
	src.Close()
	tmp.Close()
	if cerr != nil {
		os.Remove(name)
		return false, 0
	}
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), "LSINST_RELOCATED=1")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = io.Stdin, io.Stdout, io.Stderr
	runErr := cmd.Run()
	// delete it once this process is gone from it: a hidden cmd waits a few seconds and removes it
	del := exec.Command("cmd.exe", "/c", fmt.Sprintf(`ping -n 4 127.0.0.1 >nul & del /f /q "%s"`, name))
	plat.NoWindow(del)
	del.SysProcAttr.CreationFlags |= windows.DETACHED_PROCESS
	_ = del.Start()
	if runErr != nil {
		if ee, ok := runErr.(*exec.ExitError); ok {
			return true, ee.ExitCode()
		}
		fmt.Fprintf(io.Stderr, "lsinst: %v\n", runErr)
		return true, 1
	}
	return true, 0
}

var _ = syscall.SIGINT
