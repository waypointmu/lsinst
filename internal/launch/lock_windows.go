//go:build windows

package launch

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// lock allows one graphical installer at a time (a byte-range lock on a file in the temp folder, which Windows
// drops when the process ends, however it ends).
func lock(app string) (func(), bool) {
	name := strings.NewReplacer("/", "_", `\`, "_", " ", "_").Replace(app)
	f, err := os.OpenFile(filepath.Join(os.TempDir(), "lsinst-"+name+".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return func() {}, true
	}
	ol := new(windows.Overlapped)
	if err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, ol); err != nil {
		f.Close()
		return nil, false
	}
	return func() {
		_ = windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, ol)
		f.Close()
	}, true
}

func logDir() string {
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		return filepath.Join(d, "lsinst")
	}
	return filepath.Join(os.TempDir(), "lsinst")
}
