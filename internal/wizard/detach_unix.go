//go:build !windows

package wizard

import "syscall"

func detach() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }
