//go:build !windows

package elevate

import "errors"

// Start is only for Windows; elsewhere the installer elevates with pkexec or sudo.
func Start(argv []string) (*Proc, error) {
	return nil, errors.New("elevation by relaunch is only for Windows")
}
