package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/waypointmu/lsinst/internal/detect"
	"github.com/waypointmu/lsinst/internal/front"
	"github.com/waypointmu/lsinst/internal/layout"
	"github.com/waypointmu/lsinst/internal/lifecycle"
	"github.com/waypointmu/lsinst/internal/lua"
	"github.com/waypointmu/lsinst/internal/model"
	"github.com/waypointmu/lsinst/internal/plat"
	"github.com/waypointmu/lsinst/internal/record"
	"github.com/waypointmu/lsinst/internal/registry"
)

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

// runUninstall removes an install by its record: no installer script is needed. Without --scope it looks for the
// app among the person's own installs and then the system's, and --app may be left out when the executable is an
// installer for one app (launch fills it in).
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
	var f front.Front
	var events *front.Events
	switch {
	case c.events == "json":
		events = front.NewEvents(cfg.Stdout)
		f = events
	case c.front == "silent":
		f = front.NewSilent(cfg.Stderr)
	default:
		var err error
		if f, err = chooseFront(*c, cfg); err != nil {
			fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
			return 6
		}
	}
	store, err := findStore(*app, *c, cfg.Env)
	if err != nil {
		return fail(cfg, events, err, 1)
	}
	if !c.yes {
		ok, err := f.Confirm("Uninstall "+*app+"?", false)
		if err != nil {
			return fail(cfg, events, err, 1)
		}
		if !ok {
			return 3
		}
	}
	if err := lifecycle.Uninstall(context.Background(), store, f, *app); err != nil {
		return fail(cfg, events, err, exitCode(err))
	}
	if events != nil {
		events.Done(true, "")
	}
	return 0
}

// findStore is the state store that holds the app's record: the one --scope names, or else the person's own and then
// the system's.
func findStore(app string, c common, env map[string]string) (*registry.Store, error) {
	if c.scope != "" || c.stateBase != "" {
		return stateStore(c, env)
	}
	own, err := stateStore(c, env)
	if err != nil {
		return nil, err
	}
	global, gerr := registry.New(plat.GlobalStateBase())
	stores := []*registry.Store{own, global}
	if plat.IsRoot() {
		stores = []*registry.Store{global, own}
	}
	for _, s := range stores {
		if s == nil || (s == global && gerr != nil) {
			continue
		}
		if _, err := s.Load(app); err == nil {
			return s, nil
		}
	}
	return own, nil // not found: the person's own store says so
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

func stateStore(c common, envMap map[string]string) (*registry.Store, error) {
	base := c.stateBase
	if base == "" {
		env := detect.Current(envMap)
		switch c.scopeValue() {
		case record.ScopeGlobal:
			base = plat.GlobalStateBase()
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
