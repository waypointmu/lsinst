package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/waypointmu/lsinst/internal/container"
	"github.com/waypointmu/lsinst/internal/detect"
	"github.com/waypointmu/lsinst/internal/front"
	"github.com/waypointmu/lsinst/internal/layout"
	"github.com/waypointmu/lsinst/internal/lifecycle"
	"github.com/waypointmu/lsinst/internal/lua"
	"github.com/waypointmu/lsinst/internal/model"
	"github.com/waypointmu/lsinst/internal/record"
	"github.com/waypointmu/lsinst/internal/registry"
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
	case "build":
		return runBuild(args[1:], cfg)
	default:
		fmt.Fprintf(cfg.Stderr, "lsinst: unknown command %q\n\n", args[0])
		usage(cfg.Stderr)
		return 2
	}
}

type common struct {
	scope           string
	method          string
	layout          string
	prefix          string
	root            string
	channel         string
	version         string
	front           string
	yes             bool
	dryRun          bool
	offline         bool
	jsonOut         bool
	addPath         bool
	noAddPath       bool
	pathTarget      string
	pathProfile     string
	shell           string
	stateBase       string
	cacheBase       string
	allowUnverified bool
	components      []string
}

func (c *common) add(fs *flag.FlagSet) {
	fs.StringVar(&c.scope, "scope", "", "user or global")
	fs.StringVar(&c.method, "method", "", "tar, files, deb, rpm, pacman, apk, appimage, brew, native")
	fs.StringVar(&c.layout, "layout", "", "xdg, home-bin, opt, fhs, native, staged, custom")
	fs.StringVar(&c.prefix, "prefix", "", "installation prefix")
	fs.StringVar(&c.root, "root", "", "staged installation root")
	fs.StringVar(&c.channel, "channel", "", "release channel")
	fs.StringVar(&c.version, "version", "", "release version")
	fs.StringVar(&c.front, "front", "auto", "auto, console, gui, or silent")
	fs.BoolVar(&c.yes, "yes", false, "accept defaults")
	fs.BoolVar(&c.yes, "y", false, "accept defaults")
	fs.BoolVar(&c.dryRun, "dry-run", false, "resolve without changing anything")
	fs.BoolVar(&c.offline, "offline", false, "use only cached or local artifacts")
	fs.BoolVar(&c.jsonOut, "json", false, "machine-readable output")
	fs.BoolVar(&c.addPath, "add-path", false, "add the bin directory to PATH")
	fs.BoolVar(&c.noAddPath, "no-add-path", false, "do not modify PATH")
	fs.StringVar(&c.pathTarget, "path-target", "", "login, rc, both, file, or auto")
	fs.StringVar(&c.pathProfile, "path-profile", "", "profile file for PATH integration")
	fs.StringVar(&c.shell, "shell", "", "shell for PATH integration")
	fs.StringVar(&c.stateBase, "state-home", "", "override the LSI state base")
	fs.StringVar(&c.cacheBase, "cache-home", "", "override the download cache base")
	fs.BoolVar(&c.allowUnverified, "allow-unverified", false, "allow a missing checksum")
	fs.Func("component", "install this component (repeatable)", func(v string) error {
		c.components = append(c.components, v)
		return nil
	})
}

func (c *common) scopeValue() record.Scope {
	switch record.Scope(c.scope) {
	case record.ScopeGlobal:
		return record.ScopeGlobal
	case record.ScopeStaged:
		return record.ScopeStaged
	default:
		return record.ScopeUser
	}
}

func (c *common) options(f front.Front, cfg Config) lifecycle.Options {
	return lifecycle.Options{
		Scope:           c.scopeValue(),
		Method:          record.Method(c.method),
		LayoutKind:      layout.Kind(c.layout),
		Prefix:          c.prefix,
		Root:            c.root,
		Channel:         c.channel,
		Version:         c.version,
		DryRun:          c.dryRun,
		Yes:             c.yes,
		Offline:         c.offline,
		AddPath:         c.addPath,
		NoAddPath:       c.noAddPath,
		PathTarget:      c.pathTarget,
		PathProfile:     c.pathProfile,
		Shell:           c.shell,
		AllowUnverified: c.allowUnverified,
		Interactive:     cfg.Interactive,
		Front:           f,
		Env:             cfg.Env,
		Home:            cfg.Env["HOME"],
		StateBase:       c.stateBase,
		CacheBase:       c.cacheBase,
		Components:      c.components,
		GUI:             detect.HasGUI(cfg.Env),
	}
}

var valueFlags = map[string]bool{
	"scope": true, "method": true, "layout": true, "prefix": true, "root": true,
	"channel": true, "version": true, "front": true, "path-target": true,
	"path-profile": true, "shell": true, "state-home": true, "cache-home": true,
	"out": true, "o": true, "runtime": true, "gui": true, "native": true, "platform": true, "script": true,
	"component": true, "extract": true, "format": true, "arch": true, "target": true,
	"native-url-base": true,
}

func reorderArgs(args []string) []string {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if strings.HasPrefix(arg, "-") && arg != "-" {
			flags = append(flags, arg)
			name := arg
			if j := strings.IndexByte(name, '='); j >= 0 {
				name = name[:j]
			}
			name = strings.TrimLeft(name, "-")
			if valueFlags[name] && !strings.Contains(arg, "=") && i+1 < len(args) {
				flags = append(flags, args[i+1])
				i++
			}
			continue
		}
		positional = append(positional, arg)
	}
	return append(flags, positional...)
}

func newFlags(name string, errOut io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(errOut)
	fs.Usage = func() {}
	return fs
}

func runInstall(args []string, cfg Config, planning bool) int {
	args = reorderArgs(args)
	fs := newFlags("run", cfg.Stderr)
	c := &common{}
	c.add(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !planning && c.dryRun {
		planning = true
	}
	if fs.NArg() != 1 {
		fmt.Fprintf(cfg.Stderr, "lsinst: %s requires one installer.lua path\n", fs.Name())
		return 2
	}
	script, err := lua.Load(fs.Arg(0), nil)
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	defer script.Close()

	f, err := chooseFront(*c, cfg)
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 6
	}
	if !planning && !c.yes && cfg.Interactive && (c.front == "" || c.front == "auto" || c.front == "console" || c.front == "tui") {
		if err := consoleWizard(script, c, cfg); err != nil {
			fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
			return 3
		}
	}
	opt := c.options(f, cfg)
	opt.BundleRoot = cfg.Env["LSINST_BUNDLE_ROOT"]
	opt.DryRun = planning
	engine, err := lifecycle.New(script, opt)
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	if planning {
		plan, err := engine.ResolveAll(context.Background())
		if err != nil {
			fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
			return exitCode(err)
		}
		if c.jsonOut {
			return writeJSON(cfg.Stdout, plan)
		}
		printPlan(cfg.Stdout, plan)
		return 0
	}
	if err := engine.Install(context.Background()); err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return exitCode(err)
	}
	return 0
}

func runDoctor(args []string, cfg Config) int {
	args = reorderArgs(args)
	fs := newFlags("doctor", cfg.Stderr)
	c := &common{}
	c.add(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(cfg.Stderr, "lsinst: doctor requires one installer.lua path")
		return 2
	}
	script, err := lua.Load(fs.Arg(0), nil)
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	defer script.Close()

	env := detect.Current(cfg.Env)
	if c.stateBase != "" {
		env.StateBase = c.stateBase
	}
	lay, err := computeLayout(script.Product, *c, env, cfg.Env)
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	missing := requiredMissing(script.Product.Components)
	report := map[string]any{
		"os":              env.OS,
		"arch":            env.Arch,
		"libc":            env.Libc,
		"distro":          env.Distro,
		"shell":           env.Shell,
		"package_manager": env.PackageManager,
		"interactive":     env.Interactive,
		"session":         env.Session,
		"gui":             env.GUI,
		"home":            env.UserHome,
		"state":           env.StateBase,
		"cache":           env.CacheBase,
		"layout":          lay,
		"paths":           layoutPaths(lay),
		"path_ok":         env.HasPath(lay.Bin),
		"missing":         missing,
	}
	if c.jsonOut {
		return writeJSON(cfg.Stdout, report)
	}
	fmt.Fprintf(cfg.Stdout, "OS: %s/%s (%s)\n", env.OS, env.Arch, env.Distro)
	fmt.Fprintf(cfg.Stdout, "Shell: %s\n", env.Shell)
	fmt.Fprintf(cfg.Stdout, "Session: %s (GUI: %v)\n", env.Session, env.GUI)
	fmt.Fprintf(cfg.Stdout, "Package manager: %s\n", fallback(env.PackageManager, "none"))
	fmt.Fprintf(cfg.Stdout, "Layout: %s\n", lay.Kind)
	fmt.Fprintf(cfg.Stdout, "Bin: %s%s\n", lay.Bin, pathNote(env.HasPath(lay.Bin)))
	for _, key := range []string{"lib", "data", "config", "state", "cache", "opt"} {
		fmt.Fprintf(cfg.Stdout, "%s: %s\n", title(key), layoutPaths(lay)[key])
	}
	if len(missing) == 0 {
		fmt.Fprintln(cfg.Stdout, "Requirements: all present")
	} else {
		fmt.Fprintf(cfg.Stdout, "Missing: %s\n", strings.Join(missing, ", "))
	}
	return 0
}

func runRecord(args []string, cfg Config) int {
	fs := newFlags("record", cfg.Stderr)
	c := &common{}
	c.add(fs)
	app := fs.String("app", "", "application id")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *app == "" {
		fmt.Fprintln(cfg.Stderr, "lsinst: record requires --app")
		return 2
	}
	store, err := stateStore(*c, cfg.Env)
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	rec, err := store.Load(*app)
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	if c.jsonOut {
		return writeJSON(cfg.Stdout, rec)
	}
	fmt.Fprintf(cfg.Stdout, "%s %s\n", rec.Name, rec.Version)
	fmt.Fprintf(cfg.Stdout, "  app: %s\n  scope: %s\n  method: %s\n  layout: %s\n  update: %s\n  prefix: %s\n",
		rec.App, rec.Scope, rec.Method, rec.Layout, rec.UpdatePolicy, rec.Prefix)
	return 0
}

func runList(args []string, cfg Config) int {
	fs := newFlags("list", cfg.Stderr)
	c := &common{}
	c.add(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	store, err := stateStore(*c, cfg.Env)
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	list, err := store.List()
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	if c.jsonOut {
		return writeJSON(cfg.Stdout, list)
	}
	for _, rec := range list {
		fmt.Fprintf(cfg.Stdout, "%s\t%s\t%s\t%s\n", rec.App, rec.Version, rec.Scope, rec.UpdatePolicy)
	}
	return 0
}

func runUninstall(args []string, cfg Config) int {
	fs := newFlags("uninstall", cfg.Stderr)
	c := &common{}
	c.add(fs)
	app := fs.String("app", "", "application id")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *app == "" {
		fmt.Fprintln(cfg.Stderr, "lsinst: uninstall requires --app")
		return 2
	}
	f, err := chooseFront(*c, cfg)
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 6
	}
	if !c.yes {
		ok, err := f.Confirm("Uninstall "+*app+"?", false)
		if err != nil {
			fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
			return 1
		}
		if !ok {
			return 3
		}
	}
	store, err := stateStore(*c, cfg.Env)
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	if err := lifecycle.Uninstall(context.Background(), store, f, *app); err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return exitCode(err)
	}
	return 0
}

func runCheck(args []string, cfg Config) int {
	args = reorderArgs(args)
	fs := newFlags("check", cfg.Stderr)
	c := &common{}
	c.add(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(cfg.Stderr, "lsinst: check requires one installer.lua path")
		return 2
	}
	script, engine, code := loadEngine(fs.Arg(0), *c, cfg, true)
	if engine == nil {
		return code
	}
	defer script.Close()
	res, err := lifecycle.Check(context.Background(), engine.Store, engine.Opt, script.Product.Meta.ID)
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return exitCode(err)
	}
	if c.jsonOut {
		return writeJSON(cfg.Stdout, res)
	}
	fmt.Fprintf(cfg.Stdout, "%s: current %s, latest %s, update %v (%s)\n", res.App, res.Current, res.Latest, res.Newer, res.Policy)
	if res.Action != "" {
		fmt.Fprintf(cfg.Stdout, "Action: %s\n", res.Action)
	}
	return 0
}

func runUpdate(args []string, cfg Config) int {
	args = reorderArgs(args)
	fs := newFlags("update", cfg.Stderr)
	c := &common{}
	c.add(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(cfg.Stderr, "lsinst: update requires one installer.lua path")
		return 2
	}
	script, engine, code := loadEngine(fs.Arg(0), *c, cfg, true)
	if engine == nil {
		return code
	}
	defer script.Close()
	res, err := lifecycle.Check(context.Background(), engine.Store, engine.Opt, script.Product.Meta.ID)
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return exitCode(err)
	}
	if !res.Newer {
		fmt.Fprintf(cfg.Stdout, "%s %s is up to date\n", res.App, res.Current)
		return 0
	}
	switch res.Policy {
	case string(record.UpdateSelf):
	default:
		fmt.Fprintf(cfg.Stderr, "lsinst: %s uses update policy %s: %s\n", res.App, res.Policy, res.Action)
		return 8
	}
	if !c.yes {
		ok, err := engine.Front.Confirm(fmt.Sprintf("Update %s from %s to %s?", res.App, res.Current, res.Latest), false)
		if err != nil {
			fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
			return 1
		}
		if !ok {
			return 3
		}
	}
	engine.Opt.Version = res.Latest
	if err := engine.Install(context.Background()); err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return exitCode(err)
	}
	return 0
}

type inspectComponent struct {
	ID                 string   `json:"id"`
	Title              string   `json:"title"`
	Description        string   `json:"description,omitempty"`
	Group              string   `json:"group,omitempty"`
	Parent             string   `json:"parent,omitempty"`
	RequiresGUI        bool     `json:"requires_gui"`
	Default            bool     `json:"default"`
	Required           bool     `json:"required"`
	RequiresComponents []string `json:"requires_components,omitempty"`
	Scopes             []string `json:"scopes,omitempty"`
}

type inspectResult struct {
	App        string             `json:"app"`
	Name       string             `json:"name"`
	Version    string             `json:"version"`
	Layout     string             `json:"layout"`
	Prefix     string             `json:"prefix"`
	Components []inspectComponent `json:"components"`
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

func runBuild(args []string, cfg Config) int {
	args = reorderArgs(args)
	fs := newFlags("build", cfg.Stderr)
	out := fs.String("out", "", "output executable")
	fs.StringVar(out, "o", "", "output executable")
	runtimePath := fs.String("runtime", "", "lsinst runtime binary")
	guiPath := fs.String("gui", "", "optional lsinst-gui binary")
	platform := fs.String("platform", "", "target platform, e.g. linux/amd64")
	force := fs.Bool("force", false, "overwrite an existing output")
	script := fs.String("script", "", "installer script (default PACKAGE/installer.lua)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(cfg.Stderr, "lsinst: build requires one package directory")
		return 2
	}
	if *out == "" {
		fmt.Fprintln(cfg.Stderr, "lsinst: build requires -o")
		return 2
	}
	rt := *runtimePath
	if rt == "" {
		exe, err := os.Executable()
		if err != nil {
			fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
			return 1
		}
		rt = exe
	}
	res, err := container.Build(container.Options{
		PackageDir: fs.Arg(0),
		Script:     *script,
		Out:        *out,
		Runtime:    rt,
		GUI:        *guiPath,
		Platform:   *platform,
		Force:      *force,
	})
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	fmt.Fprintf(cfg.Stdout, "%s\n", res.Path)
	fmt.Fprintf(cfg.Stdout, "  sha256 %s\n", res.SHA256)
	fmt.Fprintf(cfg.Stdout, "  %d bytes, %s\n", res.Size, res.Manifest.Platform)
	if res.Manifest.GUI {
		fmt.Fprintln(cfg.Stdout, "  gui included")
	}
	return 0
}

func runInspectBundle(args []string, cfg Config) int {
	args = reorderArgs(args)
	fs := newFlags("inspect-bundle", cfg.Stderr)
	jsonOut := fs.Bool("json", false, "machine-readable output")
	extractDir := fs.String("extract", "", "extract the container to this directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(cfg.Stderr, "lsinst: inspect-bundle requires one container path")
		return 2
	}
	r, err := container.Open(fs.Arg(0))
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	if r == nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: not an lsinst container: %s\n", fs.Arg(0))
		return 1
	}
	defer r.Close()
	entries, manifest, err := r.Entries()
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	if *extractDir != "" {
		if err := r.ExtractTo(*extractDir); err != nil {
			fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
			return 1
		}
	}
	if *jsonOut {
		return writeJSON(cfg.Stdout, struct {
			Manifest container.Manifest `json:"manifest"`
			Entries  []container.Entry  `json:"entries"`
		}{manifest, entries})
	}
	fmt.Fprintf(cfg.Stdout, "%s %s (%s)\n", manifest.Name, manifest.Version, manifest.Platform)
	fmt.Fprintf(cfg.Stdout, "  app       %s\n", manifest.App)
	fmt.Fprintf(cfg.Stdout, "  gui       %v\n", manifest.GUI)
	for _, c := range manifest.Components {
		fmt.Fprintf(cfg.Stdout, "  component %s\t%s\t%s\n", c.ID, c.Version, c.Title)
	}
	fmt.Fprintf(cfg.Stdout, "  %d entries\n", len(entries))
	for _, e := range entries {
		link := ""
		if e.Link != "" {
			link = " -> " + e.Link
		}
		fmt.Fprintf(cfg.Stdout, "  %-9s %8d %s%s\n", e.Type, e.Size, e.Name, link)
	}
	return 0
}

func runInspect(args []string, cfg Config) int {
	fs := newFlags("inspect", cfg.Stderr)
	jsonOut := fs.Bool("json", false, "machine-readable output")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(cfg.Stderr, "lsinst: inspect requires one installer.lua path")
		return 2
	}
	script, err := lua.Load(fs.Arg(0), nil)
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	defer script.Close()
	home := cfg.Env["HOME"]
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	kind := script.Product.Layout.Kind
	if kind == "" {
		kind = layout.XDG
	}
	prefix := script.Product.Layout.Prefix
	if prefix == "" {
		switch kind {
		case layout.HomeBin:
			prefix = home
		case layout.FHS:
			prefix = "/usr/local"
		case layout.Native:
			prefix = "/usr"
		default:
			prefix = filepath.Join(home, ".local")
		}
	}
	res := inspectResult{App: script.Product.Meta.ID, Name: script.Product.Meta.Name, Version: script.Product.Meta.Version, Layout: string(kind), Prefix: prefix}
	for _, c := range script.Product.Components {
		res.Components = append(res.Components, inspectComponent{
			ID: c.ID, Title: c.Title, Description: c.Description, Group: c.Group, Parent: c.Parent,
			RequiresGUI: c.RequiresGUI, Default: c.Default, Required: c.Required,
			RequiresComponents: c.RequiresComponents, Scopes: c.Scopes,
		})
	}
	if *jsonOut {
		return writeJSON(cfg.Stdout, res)
	}
	fmt.Fprintf(cfg.Stdout, "%s %s\n", res.Name, res.Version)
	for _, c := range res.Components {
		fmt.Fprintf(cfg.Stdout, "  %s\t%s\tgui=%v\tdefault=%v\n", c.ID, c.Title, c.RequiresGUI, c.Default)
	}
	return 0
}

func consoleWizard(script *lua.Script, c *common, cfg Config) error {
	in := bufio.NewReader(cfg.Stdin)
	home := cfg.Env["HOME"]
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	kind := script.Product.Layout.Kind
	if kind == "" {
		kind = layout.XDG
	}
	layoutPrefix := script.Product.Layout.Prefix
	if layoutPrefix == "" {
		switch kind {
		case layout.HomeBin:
			layoutPrefix = home
		case layout.FHS:
			layoutPrefix = "/usr/local"
		case layout.Native:
			layoutPrefix = "/usr"
		default:
			layoutPrefix = filepath.Join(home, ".local")
		}
	}
	fmt.Fprintf(cfg.Stdout, "%s %s\n\n", script.Product.Meta.Name, script.Product.Meta.Version)
	fmt.Fprintln(cfg.Stdout, "Components:")
	hasGUI := detect.HasGUI(cfg.Env)
	c.components = nil
	for _, comp := range script.Product.Components {
		if comp.RequiresGUI && !hasGUI {
			fmt.Fprintf(cfg.Stdout, "  [ ] %s (disabled: no graphical session)\n", comp.Title)
			continue
		}
		if comp.Required {
			fmt.Fprintf(cfg.Stdout, "  [x] %s (required)\n", comp.Title)
			c.components = append(c.components, comp.ID)
			continue
		}
		def := "y"
		if !comp.Default {
			def = "n"
		}
		label := comp.Title
		if comp.Group != "" {
			label = "[" + comp.Group + "] " + label
		}
		if comp.RequiresGUI {
			label += " [desktop]"
		}
		if yesNo(in, cfg.Stdout, "Install "+label+"?", def) {
			c.components = append(c.components, comp.ID)
		}
	}
	if len(c.components) == 0 {
		return errors.New("no components selected")
	}
	scope := ask(in, cfg.Stdout, "Install for (u)ser or (g)lobal", "user")
	c.scope = "user"
	defaultPrefix := layoutPrefix
	if strings.HasPrefix(strings.ToLower(scope), "g") {
		c.scope = "global"
		defaultPrefix = "/usr/local"
		if script.Product.Layout.Prefix != "" {
			defaultPrefix = script.Product.Layout.Prefix
		}
	}
	c.prefix = ask(in, cfg.Stdout, "Install prefix", defaultPrefix)
	if yesNo(in, cfg.Stdout, "Add the bin directory to PATH?", "y") {
		c.addPath = true
		c.noAddPath = false
	} else {
		c.addPath = false
		c.noAddPath = true
	}
	if !yesNo(in, cfg.Stdout, "Install now?", "y") {
		return errors.New("cancelled")
	}
	return nil
}

func ask(in *bufio.Reader, out io.Writer, prompt, def string) string {
	fmt.Fprintf(out, "%s [%s]: ", prompt, def)
	line, _ := in.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		return def
	}
	return line
}

func yesNo(in *bufio.Reader, out io.Writer, prompt, def string) bool {
	ans := strings.ToLower(strings.TrimSpace(ask(in, out, prompt+" [y/n]", def)))
	return ans == "y" || ans == "yes"
}

func loadEngine(scriptPath string, c common, cfg Config, needFront bool) (*lua.Script, *lifecycle.Engine, int) {
	script, err := lua.Load(scriptPath, nil)
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return nil, nil, 1
	}
	var f front.Front = front.NewSilent(cfg.Stderr)
	if needFront {
		var err error
		f, err = chooseFront(c, cfg)
		if err != nil {
			script.Close()
			fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
			return nil, nil, 6
		}
	}
	engine, err := lifecycle.New(script, c.options(f, cfg))
	if err != nil {
		script.Close()
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return nil, nil, 1
	}
	return script, engine, 0
}

func chooseFront(c common, cfg Config) (front.Front, error) {
	switch c.front {
	case "", "auto":
		if cfg.Interactive {
			return front.NewConsole(cfg.Stdin, cfg.Stdout, cfg.Stderr, true), nil
		}
		return front.NewSilent(cfg.Stderr), nil
	case "console":
		return front.NewConsole(cfg.Stdin, cfg.Stdout, cfg.Stderr, cfg.Interactive), nil
	case "silent":
		return front.NewSilent(cfg.Stderr), nil
	case "gui":
		return nil, errors.New("the GUI front is not implemented in this build")
	default:
		return nil, fmt.Errorf("unknown front %q", c.front)
	}
}

func stateStore(c common, envMap map[string]string) (*registry.Store, error) {
	base := c.stateBase
	if base == "" {
		env := detect.Current(envMap)
		switch c.scopeValue() {
		case record.ScopeGlobal:
			base = "/var/lib"
		case record.ScopeStaged:
			if c.root == "" {
				return nil, errors.New("staged scope requires --root")
			}
			base = filepath.Join(c.root, "var", "lib")
		default:
			base = env.StateBase
		}
	}
	return registry.New(base)
}

func computeLayout(p *model.Product, c common, env detect.Environment, rawEnv map[string]string) (layout.Layout, error) {
	kind := layout.Kind(c.layout)
	if kind == "" {
		kind = p.Layout.Kind
	}
	if kind == "" {
		if c.scopeValue() == record.ScopeUser {
			kind = layout.XDG
		} else {
			kind = layout.FHS
		}
	}
	prefix := c.prefix
	if prefix == "" {
		prefix = p.Layout.Prefix
	}
	overrides := layout.Layout{Home: p.Layout.Home, Prefix: prefix, Bin: p.Layout.Bin, Lib: p.Layout.Lib, Data: p.Layout.Data, Config: p.Layout.Config, State: p.Layout.State, Cache: p.Layout.Cache, Opt: p.Layout.Opt}
	if prefix != "" {
		overrides.Prefix = prefix
	}
	em := map[string]string{}
	for k, v := range rawEnv {
		em[k] = v
	}
	if em["HOME"] == "" {
		em["HOME"] = env.UserHome
	}
	if em["PATH"] == "" {
		em["PATH"] = strings.Join(env.Path, string(os.PathListSeparator))
	}
	if em["XDG_STATE_HOME"] == "" {
		em["XDG_STATE_HOME"] = env.StateBase
	}
	if em["XDG_CACHE_HOME"] == "" {
		em["XDG_CACHE_HOME"] = env.CacheBase
	}
	return layout.Resolve(layout.Inputs{
		Kind:      kind,
		App:       shortName(p.Meta),
		UserHome:  env.UserHome,
		AppHome:   p.Layout.Home,
		Prefix:    prefix,
		Root:      c.root,
		Env:       em,
		Overrides: overrides,
	})
}

func requiredMissing(components []model.Component) []string {
	var missing []string
	for _, c := range components {
		for _, cmd := range c.Requires.Commands {
			name := strings.SplitN(cmd, ">=", 2)[0]
			name = strings.SplitN(name, "=", 2)[0]
			if _, err := exec.LookPath(name); err != nil {
				missing = append(missing, cmd)
			}
		}
	}
	return missing
}

func layoutPaths(l layout.Layout) map[string]string {
	return map[string]string{"bin": l.Bin, "lib": l.Lib, "data": l.Data, "config": l.Config, "state": l.State, "cache": l.Cache, "opt": l.Opt}
}

func shortName(m model.Meta) string {
	if m.Short != "" {
		return m.Short
	}
	if i := strings.LastIndexAny(m.ID, "/."); i >= 0 {
		return m.ID[i+1:]
	}
	return m.ID
}

func printPlan(w io.Writer, plan *lifecycle.ProductPlan) {
	fmt.Fprintf(w, "%s %s\n", plan.Name, plan.Version)
	fmt.Fprintf(w, "  app: %s\n  scope: %s\n  method: %s\n  layout: %s\n  prefix: %s\n",
		plan.App, plan.Scope, plan.Method, plan.Layout.Kind, plan.Layout.Prefix)
	for _, c := range plan.Components {
		fmt.Fprintf(w, "  component %s: %s (%s)\n", c.Component, c.Version, c.Asset.Name)
		for _, entry := range c.PathEntries {
			fmt.Fprintf(w, "    PATH %s: %s\n", entry.Dir, entry.Status)
		}
	}
	for _, key := range []string{"bin", "lib", "data", "config", "state", "cache", "opt"} {
		fmt.Fprintf(w, "  %s: %s\n", key, plan.Paths[key])
	}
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
