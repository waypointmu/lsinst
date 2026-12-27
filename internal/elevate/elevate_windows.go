//go:build windows

package elevate

import (
	"fmt"
	"os"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shell32           = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteE = shell32.NewProc("ShellExecuteExW")
)

type shellExecuteInfo struct {
	Size       uint32
	Mask       uint32
	Hwnd       uintptr
	Verb       *uint16
	File       *uint16
	Parameters *uint16
	Directory  *uint16
	Show       int32
	InstApp    uintptr
	IDList     uintptr
	Class      *uint16
	KeyClass   uintptr
	HotKey     uint32
	Icon       uintptr
	Process    windows.Handle
}

const seeMaskNoCloseProcess = 0x40

// Start runs argv with administrator rights (UAC asks the person), hidden, with its events going to a file this
// side follows. argv[0] is the program; "--events-file F" is added. It returns once the process has started, or
// with an error when the person refused the prompt.
func Start(argv []string) (*Proc, error) {
	evf, err := os.CreateTemp("", "lsinst-events-*.jsonl")
	if err != nil {
		return nil, err
	}
	events := evf.Name()
	evf.Close()
	args := append(append([]string{}, argv[1:]...), "--events-file", events)
	params := windows.ComposeCommandLine(args)

	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(argv[0])
	par, _ := windows.UTF16PtrFromString(params)
	info := shellExecuteInfo{Mask: seeMaskNoCloseProcess, Verb: verb, File: file, Parameters: par, Show: 0 /* SW_HIDE */}
	info.Size = uint32(unsafe.Sizeof(info))
	r, _, callErr := procShellExecuteE.Call(uintptr(unsafe.Pointer(&info)))
	if r == 0 {
		os.Remove(events)
		if errno, ok := callErr.(windows.Errno); ok && errno == windows.ERROR_CANCELLED {
			return nil, fmt.Errorf("administrator rights were not given (the Windows prompt was declined)")
		}
		return nil, fmt.Errorf("could not start the installer with administrator rights: %v", callErr)
	}
	h := info.Process
	done := make(chan struct{})
	ch := Follow(events, done)
	var code int
	exited := make(chan struct{})
	go func() {
		windows.WaitForSingleObject(h, windows.INFINITE)
		var c uint32
		windows.GetExitCodeProcess(h, &c)
		code = int(c)
		windows.CloseHandle(h)
		time.Sleep(150 * time.Millisecond)
		close(done)
		close(exited)
	}()
	return &Proc{
		Events: ch,
		Wait: func() (int, string, error) {
			<-exited
			var errText string
			if b, err := os.ReadFile(events + ".err"); err == nil {
				errText = string(b)
			}
			os.Remove(events)
			os.Remove(events + ".err")
			if code != 0 {
				return code, errText, fmt.Errorf("exit status %d", code)
			}
			return 0, errText, nil
		},
		Cancel: func() {
			// an elevated process cannot be signalled from here; the install is left to finish or fail
		},
	}, nil
}
