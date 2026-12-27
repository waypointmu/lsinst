package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/waypointmu/lsinst/internal/detect"
	"github.com/waypointmu/lsinst/internal/version"
)

type Config struct {
	Stdin       io.Reader
	Stdout      io.Writer
	Stderr      io.Writer
	Env         map[string]string
	Interactive bool
}

func Run(args []string, cfg Config) int {
	if cfg.Stdin == nil {
		cfg.Stdin = os.Stdin
	}
	if cfg.Stdout == nil {
		cfg.Stdout = os.Stdout
	}
	if cfg.Stderr == nil {
		cfg.Stderr = os.Stderr
	}
	if cfg.Env == nil {
		cfg.Env = environment()
	}
	if len(args) == 0 {
		usage(cfg.Stderr)
		return 2
	}
	switch args[0] {
	case "version", "--version", "-v":
		fmt.Fprintln(cfg.Stdout, version.String())
		return 0
	case "help", "--help", "-h":
		usage(cfg.Stdout)
		return 0
	case "run":
		return runInstall(args[1:], cfg, false)
	case "plan":
		return runInstall(args[1:], cfg, true)
	case "doctor":
		return runDoctor(args[1:], cfg)
	case "record":
		return runRecord(args[1:], cfg)
	case "list":
		return runList(args[1:], cfg)
	case "uninstall":
		return runUninstall(args[1:], cfg)
	case "check":
		return runCheck(args[1:], cfg)
	case "update":
		return runUpdate(args[1:], cfg)
	case "inspect":
		return runInspect(args[1:], cfg)
	case "inspect-bundle":
		return runInspectBundle(args[1:], cfg)
	case "session":
		return runSession(args[1:], cfg)
	case "build":
		return runBuild(args[1:], cfg)
	default:
		fmt.Fprintf(cfg.Stderr, "lsinst: unknown command %q\n\n", args[0])
		usage(cfg.Stderr)
		return 2
	}
}

func stringIn(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func splitList(s string) []string {
	var out []string
	for _, item := range strings.Split(s, ",") {
		item = strings.TrimSpace(item)
		if item != "" {
			out = append(out, item)
		}
	}
	return out
}

func writeJSON(w io.Writer, v any) int {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		fmt.Fprintf(w, "json: %v\n", err)
		return 1
	}
	fmt.Fprintln(w, string(b))
	return 0
}

func exitCode(err error) int {
	s := err.Error()
	switch {
	case strings.Contains(s, "checksum") || strings.Contains(s, "verification"):
		return 4
	case strings.Contains(s, "permission") || strings.Contains(s, "not permitted"):
		return 5
	case strings.Contains(s, "unsupported") || strings.Contains(s, "not implemented"):
		return 6
	case strings.Contains(s, "capability") || strings.Contains(s, "missing"):
		return 7
	case strings.Contains(s, "package-managed") || strings.Contains(s, "owned by"):
		return 8
	case strings.Contains(s, "http") || strings.Contains(s, "network") || strings.Contains(s, "release"):
		return 10
	}
	return 1
}

func title(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func pathNote(ok bool) string {
	if ok {
		return " (on PATH)"
	}
	return " (not on PATH)"
}

func fallback(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func environment() map[string]string {
	out := map[string]string{}
	for _, kv := range os.Environ() {
		if i := strings.IndexByte(kv, '='); i >= 0 {
			out[kv[:i]] = kv[i+1:]
		}
	}
	if runtime.GOOS == "windows" && out["HOME"] == "" {
		// Windows has no HOME; the layout and the state store are written in terms of it
		out["HOME"] = out["USERPROFILE"]
	}
	return out
}

func envMap(e detect.Environment) map[string]string {
	return map[string]string{
		"HOME":            e.UserHome,
		"PATH":            strings.Join(e.Path, string(filepath.ListSeparator)),
		"XDG_STATE_HOME":  e.StateBase,
		"XDG_CACHE_HOME":  e.CacheBase,
		"XDG_DATA_HOME":   envOr(e.UserHome, ".local/share"),
		"XDG_CONFIG_HOME": envOr(e.UserHome, ".config"),
	}
}

func envOr(home, rel string) string {
	if home == "" {
		return ""
	}
	return filepath.Join(home, rel)
}

func usage(w io.Writer) {
	fmt.Fprint(w, `Usage: lsinst <command> [flags]

Commands:
  run SCRIPT        Install from an installer.lua
  plan SCRIPT       Resolve and print the plan without changing anything
  doctor SCRIPT     Show detected paths, requirements, and PATH status
  inspect SCRIPT    Show the product and selectable components
  inspect-bundle FILE  List the contents of a packaged installer
  build PACKAGE     Bake a package directory into one self-contained installer
  package PACKAGE   Build native .deb/.rpm/.pkg.tar.zst/.apk packages
  record --app ID   Print an installation record
  list              List recorded installations
  check SCRIPT      Report whether a newer release exists
  update SCRIPT     Apply an update when the policy is self
  uninstall --app ID
  version           Print version information
  help              Show this help

Common flags:
  --scope user|global  --method METHOD  --layout KIND  --prefix DIR
  --channel NAME  --version VERSION  --front auto|console|silent
  --yes  --dry-run  --offline  --json
  --add-path  --no-add-path  --path-target login|rc|both|file|auto
  --path-profile FILE  --shell NAME

Build flags:
  -o OUT  --runtime PATH  --gui PATH  --native DIR  --platform linux/amd64  --force

Package flags:
  --out DIR  --format deb,rpm,archlinux,apk  --arch amd64  --target ubuntu-24.04

Inspect-bundle flags:
  --json  --extract DIR

Specification: docs/SPEC.md
Development:  docs/DEVELOPMENT-PLAN.md
`)
}
