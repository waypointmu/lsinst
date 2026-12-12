package container

import "syscall"

// noExec reports whether the filesystem holding dir refuses to run programs.
func noExec(dir string) bool {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return false
	}
	const stNoExec = 8
	return st.Flags&stNoExec != 0
}
