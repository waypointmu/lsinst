//go:build !linux

package container

func noExec(string) bool { return false }
