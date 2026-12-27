//go:build windows

package detect

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// SessionKind on Windows is "x11" when the process is on a visible window station (the interactive desktop), and
// console otherwise: a service, or an ssh login, cannot show a window.
func SessionKind(env map[string]string) Session {
	if interactiveDesktop() {
		return SessionX11
	}
	return SessionConsole
}

func hasGUI(env map[string]string) bool           { return interactiveDesktop() }
func displayReachable(env map[string]string) bool { return interactiveDesktop() }

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procGetProcessWindowStn = user32.NewProc("GetProcessWindowStation")
	procGetUserObjectInfo   = user32.NewProc("GetUserObjectInformationW")
)

const (
	uoiFlags   = 1
	wsfVisible = 1
)

type userObjectFlags struct {
	Inherit  int32
	Reserved int32
	Flags    uint32
}

func interactiveDesktop() bool {
	h, _, _ := procGetProcessWindowStn.Call()
	if h == 0 {
		return false
	}
	var f userObjectFlags
	var n uint32
	r, _, _ := procGetUserObjectInfo.Call(h, uoiFlags, uintptr(unsafe.Pointer(&f)), unsafe.Sizeof(f), uintptr(unsafe.Pointer(&n)))
	return r != 0 && f.Flags&wsfVisible != 0
}
