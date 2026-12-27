package detect

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/term"

	"github.com/waypointmu/lsinst/internal/release"
)

type Environment struct {
	OS     string
	Arch   string
	Libc   string
	Distro string
	// DistroLike lists the distribution and the ones it derives from (ID, then ID_LIKE).
	DistroLike     []string
	UserHome       string
	StateBase      string
	CacheBase      string
	Shell          string
	PackageManager string
	Interactive    bool
	Session        Session
	GUI            bool
	Path           []string
}

func Current(env map[string]string) Environment {
	home := env["HOME"]
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	state := env["LSINST_STATE_HOME"]
	if state == "" {
		state = env["XDG_STATE_HOME"]
	}
	if state == "" && home != "" {
		state = filepath.Join(home, ".local", "state")
	}
	cache := env["XDG_CACHE_HOME"]
	if cache == "" && home != "" {
		cache = filepath.Join(home, ".cache")
	}
	if runtime.GOOS == "windows" {
		local := env["LOCALAPPDATA"]
		if local == "" {
			local = os.Getenv("LOCALAPPDATA")
		}
		if env["LSINST_STATE_HOME"] == "" && local != "" {
			state = local
		}
		if local != "" {
			cache = filepath.Join(local, "cache")
		}
	}
	return Environment{
		OS:             runtime.GOOS,
		Arch:           runtime.GOARCH,
		Libc:           libc(env),
		Distro:         distro(),
		DistroLike:     distroLike(),
		UserHome:       home,
		StateBase:      state,
		CacheBase:      cache,
		Shell:          loginShell(env),
		PackageManager: packageManager(),
		Interactive:    isTerminal(os.Stdin),
		Session:        SessionKind(env),
		GUI:            HasGUI(env),
		Path:           filepath.SplitList(env["PATH"]),
	}
}

func (e Environment) Platform() release.Platform {
	arch := e.Arch
	if arch == "arm" {
		arch = "armv7"
	}
	return release.Platform{OS: e.OS, Arch: arch, Libc: e.Libc, Distro: e.Distro}
}

func (e Environment) HasPath(dir string) bool {
	dir = filepath.Clean(dir)
	for _, p := range e.Path {
		if filepath.Clean(p) == dir {
			return true
		}
	}
	return false
}

func IsTerminal(f *os.File) bool {
	return isTerminal(f)
}

// isTerminal is a real tty check. /dev/null is a character device too, and is what
// a program started from a file manager gets as stdin.
func isTerminal(f *os.File) bool {
	return f != nil && term.IsTerminal(int(f.Fd()))
}

func packageManager() string {
	for _, name := range []string{"apt-get", "dnf", "pacman", "apk", "brew"} {
		if _, err := exec.LookPath(name); err == nil {
			return name
		}
	}
	return ""
}

func distro() string {
	f, err := os.Open("/etc/os-release")
	if err != nil {
		return ""
	}
	defer f.Close()
	return parseOSRelease(f)
}

func parseOSRelease(r io.Reader) string {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "ID=") {
			return strings.Trim(strings.TrimPrefix(line, "ID="), `"'`)
		}
	}
	return ""
}

func libc(env map[string]string) string {
	if distro() == "alpine" {
		return "musl"
	}
	matches, _ := filepath.Glob("/lib/ld-musl-*.so.1")
	if len(matches) > 0 {
		return "musl"
	}
	if runtime.GOOS == "linux" {
		return "glibc"
	}
	return ""
}

func loginShell(env map[string]string) string {
	u, err := user.Current()
	if err == nil {
		if shell := passwdShell("/etc/passwd", u.Username); shell != "" {
			return shell
		}
	}
	if shell := env["SHELL"]; shell != "" {
		return shell
	}
	if shell := os.Getenv("SHELL"); shell != "" {
		return shell
	}
	return "/bin/sh"
}

func passwdShell(path, username string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	return parsePasswdShell(f, username)
}

func parsePasswdShell(r io.Reader, username string) string {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		fields := strings.Split(sc.Text(), ":")
		if len(fields) >= 7 && fields[0] == username {
			return fields[6]
		}
	}
	return ""
}

// distroLike is the os-release ID followed by ID_LIKE, so a derivative such as Linux Mint
// matches what is said about Ubuntu and Debian.
func distroLike() []string {
	f, err := os.Open("/etc/os-release")
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(line, "ID="):
			out = append([]string{strings.Trim(strings.TrimPrefix(line, "ID="), `"'`)}, out...)
		case strings.HasPrefix(line, "ID_LIKE="):
			out = append(out, strings.Fields(strings.Trim(strings.TrimPrefix(line, "ID_LIKE="), `"'`))...)
		}
	}
	return out
}
