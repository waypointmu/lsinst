package lifecycle

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/lsinst/internal/archive"
	"github.com/waypointmu/lsinst/internal/desktop"
	"github.com/waypointmu/lsinst/internal/detect"
	"github.com/waypointmu/lsinst/internal/fetch"
	"github.com/waypointmu/lsinst/internal/front"
	"github.com/waypointmu/lsinst/internal/layout"
	"github.com/waypointmu/lsinst/internal/lua"
	"github.com/waypointmu/lsinst/internal/model"
	"github.com/waypointmu/lsinst/internal/record"
	"github.com/waypointmu/lsinst/internal/registry"
	"github.com/waypointmu/lsinst/internal/release"
	"github.com/waypointmu/lsinst/internal/resolve"
	"github.com/waypointmu/lsinst/internal/semver"
	"github.com/waypointmu/lsinst/internal/shellpath"
)

type Options struct {
	Scope           record.Scope
	Method          record.Method
	LayoutKind      layout.Kind
	Prefix          string
	Root            string
	Channel         string
	Version         string
	DryRun          bool
	Yes             bool
	Offline         bool
	AddPath         bool
	NoAddPath       bool
	PathTarget      string
	PathProfile     string
	Shell           string
	AllowUnverified bool
	Interactive     bool
	Front           front.Front
	Env             map[string]string
	Home            string
	StateBase       string
	CacheBase       string
	HTTP            fetch.Doer
	Provider        release.Provider
	// Components are the ids (or groups) to install; empty means the defaults.
	Components []string
	// Exclude removes components from the selection when nothing else needs them.
	Exclude []string
	// Opts holds the values of the script's installer.option items by id.
	Opts map[string]string
	// SourceMode is auto, bundled, or fetch.
	SourceMode string
	GUI        bool
	BundleRoot string
	// Lazy builds the catalog without choosing components; the caller uses Preview and Select.
	Lazy bool
}

type Plan struct {
	App         string             `json:"app"`
	Name        string             `json:"name"`
	Version     string             `json:"version"`
	Scope       record.Scope       `json:"scope"`
	Method      record.Method      `json:"method"`
	Layout      layout.Layout      `json:"layout"`
	Component   string             `json:"component"`
	Title       string             `json:"title,omitempty"`
	RequiresGUI bool               `json:"requires_gui,omitempty"`
	Release     release.Release    `json:"release"`
	Asset       release.Asset      `json:"asset"`
	Checksums   map[string]string  `json:"checksums,omitempty"`
	Channel     string             `json:"channel"`
	Paths       map[string]string  `json:"paths"`
	PathEntries []record.PathEntry `json:"path_entries,omitempty"`
	DryRun      bool               `json:"dry_run"`
	// Origin is bundled, fetched, or script.
	Origin string `json:"origin"`
	Stage  string `json:"-"`
}

type ProductPlan struct {
	App        string            `json:"app"`
	Name       string            `json:"name"`
	Version    string            `json:"version"`
	Scope      record.Scope      `json:"scope"`
	Method     record.Method     `json:"method"`
	Layout     layout.Layout     `json:"layout"`
	Channel    string            `json:"channel"`
	Paths      map[string]string `json:"paths"`
	DryRun     bool              `json:"dry_run"`
	Components []*Plan           `json:"components"`
}

type Engine struct {
	Script       *lua.Script
	Front        front.Front
	Opt          Options
	Env          detect.Environment
	Fetch        *fetch.Client
	Store        *registry.Store
	Existing     *record.Record
	staging      string
	activeLayout layout.Layout
	extra        []record.FileEntry
	atUninstall  []record.Command
	component    model.Component
	components   []model.Component
	Tree         *resolve.Tree
	Unavailable  map[string]string
	Selection    resolve.Result
	asked        map[string]bool
}

func New(script *lua.Script, opt Options) (*Engine, error) {
	if script == nil {
		return nil, errors.New("lifecycle: script is required")
	}
	if opt.Front == nil {
		opt.Front = front.NewSilent(os.Stderr)
	}
	envMap := opt.Env
	if envMap == nil {
		envMap = environment()
	}
	opt.Env = envMap
	if opt.Scope == "" {
		opt.Scope = record.ScopeUser
	}
	env := detect.Current(envMap)
	if opt.Home != "" {
		env.UserHome = opt.Home
	}
	if opt.StateBase != "" {
		env.StateBase = opt.StateBase
	}
	if opt.CacheBase != "" {
		env.CacheBase = opt.CacheBase
	}
	stateBase := env.StateBase
	switch opt.Scope {
	case record.ScopeGlobal:
		stateBase = "/var/lib"
	case record.ScopeStaged:
		if opt.Root == "" {
			return nil, errors.New("lifecycle: staged scope requires a root")
		}
		stateBase = filepath.Join(opt.Root, "var", "lib")
	}
	store, err := registry.New(stateBase)
	if err != nil {
		return nil, err
	}
	cacheDir := filepath.Join(env.CacheBase, "lsinst")
	fc := &fetch.Client{
		HTTP:      opt.HTTP,
		CacheDir:  cacheDir,
		Offline:   opt.Offline,
		UserAgent: "lsinst",
	}
	e := &Engine{Script: script, Front: opt.Front, Opt: opt, Env: env, Fetch: fc, Store: store}
	script.SetHost(e)
	if rec, err := store.Load(script.Product.Meta.ID); err == nil {
		e.Existing = &rec
	}
	if err := e.buildCatalog(context.Background()); err != nil {
		return nil, err
	}
	if !opt.Lazy {
		if err := e.Select(opt.Components, opt.Exclude); err != nil {
			return nil, err
		}
	}
	return e, nil
}

func (e *Engine) Layout() (layout.Layout, error) { return e.resolveLayout() }

func (e *Engine) resolveLayout() (layout.Layout, error) {
	meta := e.Script.Product.Meta
	app := appShort(meta)
	scope := e.Opt.Scope
	if scope == "" {
		scope = record.ScopeUser
	}
	kind := e.Opt.LayoutKind
	if kind == "" {
		kind = e.Script.Product.Layout.Kind
	}
	if kind == "" {
		if scope == record.ScopeUser {
			kind = layout.XDG
		} else {
			kind = layout.FHS
		}
	}
	if runtime.GOOS == "windows" && kind != layout.Staged && kind != layout.Custom {
		kind = layout.Windows
	}
	overrides := layout.Layout{
		Home:   e.Script.Product.Layout.Home,
		Prefix: e.Script.Product.Layout.Prefix,
		Bin:    e.Script.Product.Layout.Bin,
		Lib:    e.Script.Product.Layout.Lib,
		Data:   e.Script.Product.Layout.Data,
		Config: e.Script.Product.Layout.Config,
		State:  e.Script.Product.Layout.State,
		Cache:  e.Script.Product.Layout.Cache,
		Opt:    e.Script.Product.Layout.Opt,
	}
	if scope == record.ScopeGlobal && (kind == layout.XDG || kind == layout.HomeBin || kind == layout.Opt) {
		kind = layout.FHS
		overrides = layout.Layout{}
	}
	if kind == layout.Windows {
		// where a machine-wide install goes is the script's global_prefix, else the program folder of the system
		overrides.Prefix = e.Script.Product.Layout.Prefix
		if scope == record.ScopeGlobal {
			overrides.Prefix = e.Script.Product.Layout.GlobalPrefix
		}
	}
	prefix := e.Opt.Prefix
	if prefix == "" {
		prefix = overrides.Prefix
	}
	if prefix != "" {
		overrides.Prefix = prefix
	}
	return layout.Resolve(layout.Inputs{
		Kind:      kind,
		App:       app,
		UserHome:  e.Env.UserHome,
		AppHome:   e.Script.Product.Layout.Home,
		Prefix:    prefix,
		Root:      e.Opt.Root,
		Env:       e.Opt.Env,
		Overrides: overrides,
		Global:    scope == record.ScopeGlobal,
	})
}

func (e *Engine) ResolveAll(ctx context.Context) (*ProductPlan, error) {
	lay, err := e.resolveLayout()
	if err != nil {
		return nil, err
	}
	meta := e.Script.Product.Meta
	scope := e.Opt.Scope
	if scope == "" {
		scope = record.ScopeUser
	}
	method := e.Opt.Method
	if method == "" {
		if scope == record.ScopeUser {
			method = record.MethodTar
		} else {
			method = record.MethodFiles
		}
	}
	channel := e.Opt.Channel
	if channel == "" {
		channel = meta.Channel
	}
	if channel == "" {
		channel = "stable"
	}
	product := &ProductPlan{
		App: meta.ID, Name: meta.Name, Version: meta.Version,
		Scope: scope, Method: method, Layout: lay, Channel: channel,
		Paths: paths(lay), DryRun: e.Opt.DryRun,
	}
	for _, c := range e.components {
		p, err := e.resolveComponent(ctx, c, lay, scope, method, channel)
		if err != nil {
			return nil, fmt.Errorf("lifecycle: component %s: %w", c.ID, err)
		}
		product.Components = append(product.Components, p)
	}
	if len(product.Components) == 0 {
		return nil, errors.New("lifecycle: no components selected")
	}
	return product, nil
}

func (e *Engine) resolveComponent(ctx context.Context, c model.Component, lay layout.Layout, scope record.Scope, method record.Method, channel string) (*Plan, error) {
	switch c.Source.Provider {
	case "none":
		return e.scriptPlan(c, lay, scope), nil
	case "local":
		return e.bundledPlan(c, c.Source, lay, scope)
	}
	if c.Bundled == nil {
		return e.fetchPlan(ctx, c, lay, scope, method, channel)
	}
	mode := e.Opt.SourceMode
	// an installer option with the id "source" (auto, bundled, fetch or ask) is the person's choice on the options page
	if (mode == "" || mode == "auto") && validSource(e.Opt.Opts["source"]) {
		mode = e.Opt.Opts["source"]
	}
	if (mode == "" || mode == "auto") && e.Script.Product.Meta.Source != "" {
		mode = e.Script.Product.Meta.Source
	}
	if mode == "" || mode == "auto" {
		mode = "auto"
		if e.Opt.Offline {
			mode = "bundled"
		}
	}
	if mode == "ask" {
		if e.Opt.Offline {
			return e.bundledPlan(c, *c.Bundled, lay, scope)
		}
		return e.askPlan(ctx, c, lay, scope, method, channel)
	}
	switch mode {
	case "bundled":
		return e.bundledPlan(c, *c.Bundled, lay, scope)
	case "fetch":
		return e.fetchPlan(ctx, c, lay, scope, method, channel)
	}
	p, err := e.fetchPlan(ctx, c, lay, scope, method, channel)
	if err != nil {
		e.Front.Message(front.LevelWarn, fmt.Sprintf("%s: using the bundled copy (%v)", c.ID, err))
		return e.bundledPlan(c, *c.Bundled, lay, scope)
	}
	if bv := c.Bundled.Version; bv != "" && !semver.Newer(bv, p.Version) {
		return e.bundledPlan(c, *c.Bundled, lay, scope)
	}
	return p, nil
}

func validSource(m string) bool {
	return m == "auto" || m == "bundled" || m == "fetch" || m == "ask"
}

// askPlan installs the copy in the installer unless a newer release exists online and the person says to take it.
// A front end that cannot ask (the graphical one, scripts, --yes) gets the bundled copy and a note saying how to
// take the newer one; no connection means the bundled copy, quietly.
func (e *Engine) askPlan(ctx context.Context, c model.Component, lay layout.Layout, scope record.Scope, method record.Method, channel string) (*Plan, error) {
	bundled := func() (*Plan, error) { return e.bundledPlan(c, *c.Bundled, lay, scope) }
	p, err := e.fetchPlan(ctx, c, lay, scope, method, channel)
	if err != nil {
		e.Front.Message(front.LevelWarn, fmt.Sprintf("%s: could not look for a newer release (%v); using the copy in this installer", c.ID, err))
		return bundled()
	}
	bv := c.Bundled.Version
	if bv == "" || !semver.Newer(bv, p.Version) {
		return bundled()
	}
	if e.asked == nil {
		e.asked = map[string]bool{}
	}
	if take, done := e.asked[c.ID]; done {
		if take {
			return p, nil
		}
		return bundled()
	}
	title := c.Title
	if title == "" {
		title = c.ID
	}
	e.Front.Message(front.LevelWarn, fmt.Sprintf("A newer %s is available online: %s (this installer carries %s).", title, p.Version, bv))
	take, err := e.Front.Confirm(fmt.Sprintf("Install %s %s from the web instead of the %s in this installer?", title, p.Version, bv), false)
	if err != nil {
		take = false
	}
	e.asked[c.ID] = take
	if !take {
		e.Front.Message(front.LevelWarn, "Using the copy in this installer (run it again with --opt source=auto to take the newer release).")
		return bundled()
	}
	return p, nil
}

func (e *Engine) basePlan(c model.Component, lay layout.Layout, scope record.Scope, method record.Method) *Plan {
	return &Plan{
		App: e.Script.Product.Meta.ID, Name: e.Script.Product.Meta.Name,
		Scope: scope, Method: method, Layout: lay, Component: c.ID, Title: c.Title,
		RequiresGUI: c.RequiresGUI, Paths: paths(lay), DryRun: e.Opt.DryRun,
	}
}

func (e *Engine) scriptPlan(c model.Component, lay layout.Layout, scope record.Scope) *Plan {
	p := e.basePlan(c, lay, scope, record.MethodFiles)
	p.Version = c.Source.Version
	if p.Version == "" {
		p.Version = e.Script.Product.Meta.Version
	}
	p.Channel, p.Origin = "script", "script"
	return p
}

func (e *Engine) bundledPlan(c model.Component, src model.Source, lay layout.Layout, scope record.Scope) (*Plan, error) {
	if src.Path == "" {
		return nil, fmt.Errorf("local source path is required")
	}
	fi, err := os.Stat(src.Path)
	if err != nil {
		return nil, fmt.Errorf("local source %q: %w", src.Path, err)
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("local source is not a directory: %s", src.Path)
	}
	p := e.basePlan(c, lay, scope, record.MethodFiles)
	p.Version = src.Version
	if p.Version == "" {
		p.Version = e.Script.Product.Meta.Version
	}
	p.Channel, p.Origin, p.Stage = "local", "bundled", src.Path
	if err := e.planPath(p, c, lay, scope); err != nil {
		return nil, err
	}
	return p, nil
}

func (e *Engine) fetchPlan(ctx context.Context, c model.Component, lay layout.Layout, scope record.Scope, method record.Method, channel string) (*Plan, error) {
	provider, err := e.provider(c.Source)
	if err != nil {
		return nil, err
	}
	rels, err := provider.Releases(ctx)
	if err != nil {
		return nil, err
	}
	var rel release.Release
	if e.Opt.Version != "" {
		rel, err = release.FindVersion(rels, e.Opt.Version)
	} else if c.Source.Provider == "path" && len(rels) > 0 {
		rel = rels[0]
	} else {
		rel, err = release.PickLatest(rels, channel)
	}
	if err != nil {
		return nil, err
	}
	asset, err := release.AssetFor(rel, c.Source.Asset, e.Env.Platform())
	if err != nil {
		return nil, err
	}
	if c.Source.Checksums == "" {
		return nil, fmt.Errorf("source checksums file is required")
	}
	sums, err := provider.Checksums(ctx, rel, c.Source.Checksums)
	if err != nil {
		return nil, err
	}
	p := e.basePlan(c, lay, scope, method)
	p.Version, p.Channel, p.Origin = rel.Version(), channel, "fetched"
	p.Release, p.Asset, p.Checksums = rel, asset, sums
	if err := e.planPath(p, c, lay, scope); err != nil {
		return nil, err
	}
	return p, nil
}

func (e *Engine) planPath(p *Plan, c model.Component, lay layout.Layout, scope record.Scope) error {
	if c.Install.Path == nil || scope != record.ScopeUser {
		return nil
	}
	dirs, err := pathDirs(lay, c.Install.Path.Dirs)
	if err != nil {
		return err
	}
	for _, dir := range dirs {
		entry := record.PathEntry{Dir: dir, Shell: e.Env.Shell, Status: record.PathAdded}
		if e.Opt.NoAddPath {
			entry.Status = record.PathDeclined
		} else if e.Env.HasPath(dir) {
			entry.Status = record.PathAlreadyPresent
		}
		p.PathEntries = append(p.PathEntries, entry)
	}
	return nil
}

func (e *Engine) Resolve(ctx context.Context) (*Plan, error) {
	product, err := e.ResolveAll(ctx)
	if err != nil {
		return nil, err
	}
	return product.Components[0], nil
}

func (e *Engine) Install(ctx context.Context) error {
	e.atUninstall = nil
	product, err := e.ResolveAll(ctx)
	if err != nil {
		return err
	}
	if e.Opt.DryRun {
		e.Front.Info("Plan", fmt.Sprintf("%s %s -> %d component(s) in %s (%s/%s)",
			product.Name, product.Version, len(product.Components), product.Layout.Prefix, product.Scope, product.Method))
		return nil
	}
	first := product.Components[0]
	if e.Existing != nil {
		if e.Existing.ManagedBy != nil {
			return fmt.Errorf("lifecycle: %s is owned by %s; use the package manager", e.Existing.App, *e.Existing.ManagedBy)
		}
		if e.Existing.UpdatePolicy == record.UpdatePackageManager {
			return fmt.Errorf("lifecycle: %s is package-managed and cannot be replaced by lsinst", e.Existing.App)
		}
		if e.Existing.Scope != product.Scope {
			return fmt.Errorf("lifecycle: existing install uses scope %s, not %s", e.Existing.Scope, product.Scope)
		}
		if e.Existing.Version != "" && !semver.Newer(e.Existing.Version, product.Version) && e.Existing.Version != product.Version {
			e.Front.Message(front.LevelWarn, fmt.Sprintf("existing version %s is newer than %s", e.Existing.Version, product.Version))
		}
	}

	tmp, err := os.MkdirTemp("", "lsinst-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	hookCtx := e.luaContext("install", first)
	if err := e.Script.CallHook(ctx, "pre_install", hookCtx); err != nil {
		return err
	}

	var files []record.FileEntry
	var desktop, icons []string
	var pathEntries []record.PathEntry
	for idx, plan := range product.Components {
		c, ok := e.componentByID(plan.Component)
		if !ok {
			return fmt.Errorf("lifecycle: component %s is not selected", plan.Component)
		}
		e.component = c
		stage := plan.Stage
		switch plan.Origin {
		case "bundled", "script":
		default:
			sum := plan.Checksums[plan.Asset.Name]
			if sum == "" && !e.Opt.AllowUnverified {
				return fmt.Errorf("lifecycle: %s has no checksum entry", plan.Asset.Name)
			}
			if sum == "" {
				e.Front.Message(front.LevelWarn, "installing an unverified artifact")
			}
			artifact := filepath.Join(tmp, plan.Component+"-"+plan.Asset.Name)
			e.Front.Progress(front.ProgressEvent{Step: "Downloading " + name(plan) + " " + plan.Version, Component: plan.Component, Current: idx + 1, Total: len(product.Components)})
			if _, err := e.Fetch.Download(ctx, plan.Asset.URL, artifact, sum); err != nil {
				return err
			}
			stage = filepath.Join(tmp, "stage-"+plan.Component)
			e.Front.Progress(front.ProgressEvent{Step: "Unpacking " + name(plan), Component: plan.Component, Current: idx + 1, Total: len(product.Components)})
			switch c.Payload.Kind {
			case "", "archive":
				if _, err := archive.Extract(artifact, stage); err != nil {
					return err
				}
				stage, err = unwrapSingleDir(stage)
				if err != nil {
					return err
				}
			default:
				return fmt.Errorf("lifecycle: payload kind %q is not implemented yet", c.Payload.Kind)
			}
		}

		e.staging = stage
		e.activeLayout = plan.Layout
		e.extra = nil
		compCtx := e.luaContext("install", plan)
		if err := e.Script.CallComponentHook(ctx, plan.Component, "pre_install", compCtx); err != nil {
			return err
		}
		e.Front.Progress(front.ProgressEvent{Step: "Installing " + name(plan), Component: plan.Component, Current: idx + 1, Total: len(product.Components)})
		componentFiles, componentDesktop, componentIcons, err := e.apply(plan, stage)
		if err != nil {
			return err
		}
		files = append(files, componentFiles...)
		desktop = append(desktop, componentDesktop...)
		icons = append(icons, componentIcons...)
		if err := e.Script.CallComponentHook(ctx, plan.Component, "install", compCtx); err != nil {
			return err
		}
		if err := e.Script.CallComponentHook(ctx, plan.Component, "post_install", compCtx); err != nil {
			return err
		}
		files = append(files, e.extra...)
		e.checkSystemLibraries(c, plan)
		entries, err := e.integratePath(ctx, plan)
		if err != nil {
			return err
		}
		pathEntries = append(pathEntries, entries...)
	}
	e.staging = ""
	e.activeLayout = layout.Layout{}

	if err := e.Script.CallHook(ctx, "post_install", hookCtx); err != nil {
		return err
	}
	rec := e.buildRecord(product, files, dedupe(desktop), dedupe(icons), dedupePathEntries(pathEntries))
	if err := e.Store.Save(rec); err != nil {
		return err
	}
	if e.Existing != nil {
		e.removeOldFiles(*e.Existing, rec)
	}
	e.Front.Info("Installed", fmt.Sprintf("%s %s in %s", rec.Name, rec.Version, rec.Prefix))
	return nil
}

func unwrapSingleDir(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	if len(entries) == 1 && entries[0].IsDir() {
		return filepath.Join(dir, entries[0].Name()), nil
	}
	return dir, nil
}

func (e *Engine) apply(plan *Plan, stage string) ([]record.FileEntry, []string, []string, error) {
	c := e.component
	lay := plan.Layout
	if err := ensureDirs(lay); err != nil {
		return nil, nil, nil, err
	}
	var files []record.FileEntry
	var desktop []string
	var icons []string

	if c.Install.Binary != nil {
		src, err := stagePath(stage, c.Install.Binary.From)
		if err != nil {
			return nil, nil, nil, err
		}
		dst, err := e.dest(lay, c.Install.Binary.To)
		if err != nil {
			return nil, nil, nil, err
		}
		entry, err := e.copyFileRecord(src, dst, "")
		if err != nil {
			return nil, nil, nil, fmt.Errorf("binary %s: %w", c.Install.Binary.From, err)
		}
		files = append(files, entry)
	}
	for _, action := range c.Install.Files {
		src, err := stagePath(stage, action.From)
		if err != nil {
			return nil, nil, nil, err
		}
		dst, err := e.dest(lay, action.To)
		if err != nil {
			return nil, nil, nil, err
		}
		entries, err := e.copyPathRecords(src, dst, action.Mode)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("files %s: %w", action.From, err)
		}
		files = append(files, entries...)
	}
	for _, man := range c.Install.Man {
		src, err := stagePath(stage, man)
		if err != nil {
			return nil, nil, nil, err
		}
		dst := filepath.Join(e.manDir(lay), filepath.Base(man))
		entry, err := e.copyFileRecord(src, dst, "")
		if err != nil {
			return nil, nil, nil, err
		}
		files = append(files, entry)
	}
	for shell, name := range c.Install.Completion {
		src, err := stagePath(stage, name)
		if err != nil {
			return nil, nil, nil, err
		}
		dir := e.completionDir(lay, shell)
		if dir == "" {
			continue
		}
		dst := filepath.Join(dir, filepath.Base(name))
		entry, err := e.copyFileRecord(src, dst, "")
		if err != nil {
			return nil, nil, nil, err
		}
		files = append(files, entry)
	}
	if c.Install.Desktop != nil {
		desktopFiles, iconFiles, err := e.installDesktop(plan, stage)
		if err != nil {
			return nil, nil, nil, err
		}
		files = append(files, desktopFiles...)
		desktop = append(desktop, names(desktopFiles)...)
		icons = append(icons, iconFiles...)
	}
	if c.Install.Icon != nil {
		iconFiles, err := e.installIcons(plan, stage)
		if err != nil {
			return nil, nil, nil, err
		}
		files = append(files, iconFiles...)
		icons = append(icons, names(iconFiles)...)
	}
	if c.Install.Service != nil || len(c.Install.Env) > 0 {
		e.Front.Message(front.LevelWarn, "service/env install actions are not implemented yet")
	}
	return files, dedupe(desktop), dedupe(icons), nil
}

func (e *Engine) integratePath(ctx context.Context, plan *Plan) ([]record.PathEntry, error) {
	if e.component.Install.Path == nil || plan.Scope != record.ScopeUser {
		return nil, nil
	}
	dirs, err := pathDirs(plan.Layout, e.component.Install.Path.Dirs)
	if err != nil {
		return nil, err
	}
	shell := e.Opt.Shell
	if shell == "" {
		shell = e.Env.Shell
	}
	// the player's --path-target first, then what the script asked for its component, then auto
	target := shellpath.Target(e.Opt.PathTarget)
	if target == "" {
		target = shellpath.Target(e.component.Install.Path.Target)
	}
	if target == "" {
		target = shellpath.TargetAuto
	}
	backupDir, _ := e.Store.BackupPath("")
	var entries []record.PathEntry
	for _, dir := range dirs {
		entry := record.PathEntry{Dir: dir, Shell: shellpath.NormalizeShell(shell), Status: record.PathAdded}
		if e.Opt.NoAddPath {
			entry.Status = record.PathDeclined
			entries = append(entries, entry)
			continue
		}
		if e.Env.HasPath(dir) {
			entry.Status = record.PathAlreadyPresent
			entries = append(entries, entry)
			continue
		}
		if !e.Opt.Yes && !e.Opt.AddPath { // --add-path, or the wizard's yes, is the answer: not asked twice
			if !e.Opt.Interactive {
				entry.Status = record.PathDeclined
				entries = append(entries, entry)
				continue
			}
			ok, err := e.Front.Confirm(fmt.Sprintf("Add %s to PATH?", dir), true)
			if err != nil {
				return nil, err
			}
			if !ok {
				entry.Status = record.PathDeclined
				entries = append(entries, entry)
				continue
			}
		}
		res, err := shellpath.Ensure(shellpath.Request{
			Dir:       dir,
			Shell:     shell,
			Home:      e.Env.UserHome,
			Target:    target,
			Profile:   e.Opt.PathProfile,
			BackupDir: backupDir,
		})
		if err != nil {
			entry.Status = record.PathFailed
			if strings.Contains(err.Error(), "unsupported shell") {
				entry.Status = record.PathUnsupported
			}
			e.Front.Message(front.LevelWarn, fmt.Sprintf("PATH integration for %s: %v", dir, err))
			entries = append(entries, entry)
			continue
		}
		entries = append(entries, res.Entries...)
	}
	return entries, nil
}

func (e *Engine) buildRecord(product *ProductPlan, files []record.FileEntry, desktop, icons []string, paths []record.PathEntry) record.Record {
	now := time.Now().UTC()
	created := now
	if e.Existing != nil && !e.Existing.CreatedAt.IsZero() {
		created = e.Existing.CreatedAt
	}
	var managed *string
	if e.Existing != nil {
		managed = e.Existing.ManagedBy
	}
	first := product.Components[0]
	firstModel, _ := e.componentByID(first.Component)
	components := make([]record.Component, 0, len(product.Components))
	for _, p := range product.Components {
		c, _ := e.componentByID(p.Component)
		components = append(components, record.Component{
			ID: p.Component, Version: p.Version,
			Source: &record.Source{
				Provider: c.Source.Provider, Repo: c.Source.Repo, Path: c.Source.Path,
				URL: c.Source.URL, Tag: p.Release.Tag, Asset: p.Asset.Name,
				SHA256: p.Checksums[p.Asset.Name],
			},
		})
	}
	rec := record.Record{
		Format:       record.FormatV1,
		App:          product.App,
		Name:         product.Name,
		Version:      product.Version,
		Scope:        product.Scope,
		Method:       product.Method,
		ManagedBy:    managed,
		UpdatePolicy: derivePolicy(product.Scope, product.Method, firstModel.Update.Policy, managed),
		Channel:      product.Channel,
		Prefix:       product.Layout.Prefix,
		Layout:       product.Layout.Kind,
		Paths:        product.Paths,
		Source: &record.Source{
			Provider: firstModel.Source.Provider, Repo: firstModel.Source.Repo,
			Path: firstModel.Source.Path, URL: firstModel.Source.URL,
			Tag: first.Release.Tag, Asset: first.Asset.Name,
			SHA256: first.Checksums[first.Asset.Name],
		},
		Components: components,
		Files:      files,
		Uninstall:  slices.Clone(e.atUninstall),
		Integration: record.Integration{
			Desktop:     desktop,
			Icons:       icons,
			PathEntries: paths,
		},
		Selection: e.selection(product),
		CreatedAt: created,
		UpdatedAt: now,
		Generator: "lsinst dev",
	}
	if e.Existing != nil {
		// one step back, for a roll back; not the whole history (each record would carry every one before it)
		prev := *e.Existing
		prev.Previous = nil
		rec.Previous = &prev
	}
	rec.Integration.PathEntries = keepPathBlocks(e.Existing, rec.Integration.PathEntries)
	return rec
}

// selection is what the person chose, as the next run's starting point.
func (e *Engine) selection(product *ProductPlan) *record.Selection {
	sel := &record.Selection{}
	for _, p := range product.Components {
		sel.Components = append(sel.Components, p.Component)
	}
	for _, c := range e.Script.Product.Components {
		if !c.Group && e.Unavailable[c.ID] == "" {
			sel.Offered = append(sel.Offered, c.ID)
		}
	}
	if len(e.Opt.Opts) > 0 {
		sel.Options = map[string]string{}
		for k, v := range e.Opt.Opts {
			sel.Options[k] = v
		}
	}
	switch {
	case e.Opt.NoAddPath:
		no := false
		sel.AddPath = &no
	case e.Opt.AddPath:
		yes := true
		sel.AddPath = &yes
	}
	return sel
}

// keepPathBlocks keeps the PATH blocks an earlier install of this app added, when this run did not add them again
// (the directory was on PATH by then, or PATH was left alone): they are still in the person's profile, and the record
// is how the uninstall knows to take them out.
func keepPathBlocks(old *record.Record, now []record.PathEntry) []record.PathEntry {
	if old == nil {
		return now
	}
	added := map[string]bool{}
	for _, p := range now {
		if p.Status == record.PathAdded {
			added[p.Dir] = true
		}
	}
	var out []record.PathEntry
	for _, p := range now {
		if p.Status != record.PathAdded && p.Profile == "" && hasAddedFor(old, p.Dir) && !added[p.Dir] {
			continue // replaced by the earlier entries below
		}
		out = append(out, p)
	}
	for _, p := range old.Integration.PathEntries {
		if p.Status == record.PathAdded && !added[p.Dir] {
			out = append(out, p)
		}
	}
	return dedupePathEntries(out)
}

func hasAddedFor(r *record.Record, dir string) bool {
	for _, p := range r.Integration.PathEntries {
		if p.Dir == dir && p.Status == record.PathAdded {
			return true
		}
	}
	return false
}

func (e *Engine) removeOldFiles(old record.Record, next record.Record) {
	keep := map[string]bool{}
	for _, f := range next.Files {
		keep[f.Path] = true
	}
	for _, f := range old.Files {
		if keep[f.Path] {
			continue
		}
		if f.Type == record.FileDir {
			continue
		}
		if f.Config && !unchanged(f) {
			continue
		}
		_ = os.Remove(f.Path)
		removeEmptyParents(filepath.Dir(f.Path), next.Prefix)
	}
}

func (e *Engine) provider(src model.Source) (release.Provider, error) {
	if e.Opt.Provider != nil {
		return e.Opt.Provider, nil
	}
	switch src.Provider {
	case "github":
		return &release.GitHub{
			Repo:        src.Repo,
			APIBase:     e.Opt.Env["LSINST_API_BASE"],
			WebBase:     e.Opt.Env["LSINST_WEB_BASE"],
			ReleaseBase: e.Opt.Env["LSINST_RELEASE_BASE"],
			HTTP:        e.Opt.HTTP,
			UserAgent:   "lsinst",
		}, nil
	case "path":
		version := src.Version
		if version == "" {
			version = e.Script.Product.Meta.Version
		}
		return &release.Path{
			Dir:       src.Path,
			Version:   version,
			AssetName: src.Asset,
		}, nil
	}
	return nil, fmt.Errorf("lifecycle: unsupported provider %q", src.Provider)
}

func (e *Engine) luaContext(mode string, plan *Plan) lua.Context {
	shell := e.Opt.Shell
	if shell == "" {
		shell = e.Env.Shell
	}
	return lua.Context{
		Mode:        mode,
		Scope:       plan.Scope,
		Method:      plan.Method,
		Prefix:      plan.Layout.Prefix,
		Layout:      plan.Layout,
		Paths:       plan.Paths,
		Version:     plan.Version,
		Channel:     e.Opt.Channel,
		Shell:       shell,
		PathProfile: e.Opt.PathProfile,
		DryRun:      e.Opt.DryRun,
		Component:   plan.Component,
		GUI:         e.Opt.GUI,
		OS:          runtime.GOOS,
		Distro:      e.Env.Distro,
		Arch:        e.Env.Arch,
		Offline:     e.Opt.Offline,
		Options:     e.Opt.Opts,
		Selected:    e.Selection.InstallSet(),
	}
}

func (e *Engine) componentByID(id string) (model.Component, bool) {
	for _, c := range e.Script.Product.Components {
		if c.ID == id {
			return c, true
		}
	}
	return model.Component{}, false
}

func appShort(m model.Meta) string {
	if m.Short != "" {
		return m.Short
	}
	id := m.ID
	if i := strings.LastIndexAny(id, "/."); i >= 0 {
		return id[i+1:]
	}
	return id
}

func paths(l layout.Layout) map[string]string {
	return map[string]string{
		"bin":    l.Bin,
		"lib":    l.Lib,
		"data":   l.Data,
		"config": l.Config,
		"state":  l.State,
		"cache":  l.Cache,
		"opt":    l.Opt,
	}
}

func derivePolicy(scope record.Scope, method record.Method, requested string, managed *string) record.UpdatePolicy {
	if managed != nil {
		return record.UpdatePackageManager
	}
	switch method {
	case record.MethodDeb, record.MethodRPM, record.MethodPacman, record.MethodAPK, record.MethodNative, record.MethodBrew:
		return record.UpdatePackageManager
	}
	if requested != "" && requested != "auto" {
		return record.UpdatePolicy(requested)
	}
	if scope == record.ScopeUser {
		return record.UpdateSelf
	}
	return record.UpdateManual
}

func ensureDirs(l layout.Layout) error {
	// only what the install uses; config, state, cache and opt appear when something is put there
	dirs := []string{l.Bin, l.Lib, l.Data}
	if l.Kind == layout.Opt {
		dirs = append(dirs, l.Opt)
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return nil
}

func stagePath(stage, name string) (string, error) {
	if name == "" {
		return "", errors.New("lifecycle: empty source path")
	}
	if filepath.IsAbs(name) {
		return "", fmt.Errorf("lifecycle: source path must be relative: %s", name)
	}
	path := filepath.Join(stage, name)
	if !within(stage, path) {
		return "", fmt.Errorf("lifecycle: source path escapes staging: %s", name)
	}
	return path, nil
}

// dest is destPath for this engine; it also knows the user's home folder, so a
// script can put a file in a fixed place of the user's account ($userhome/...).
func (e *Engine) dest(l layout.Layout, name string) (string, error) {
	if rest, ok := strings.CutPrefix(name, "$userhome/"); ok {
		if e.Opt.Scope != record.ScopeUser || e.Env.UserHome == "" {
			return "", fmt.Errorf("lifecycle: $userhome is only for user installs: %s", name)
		}
		path := filepath.Join(e.Env.UserHome, rest)
		if !within(e.Env.UserHome, path) {
			return "", fmt.Errorf("lifecycle: destination escapes the home folder: %s", name)
		}
		return path, nil
	}
	// $root/<path> is a place outside the install's own folders, such as /etc: for a system-wide
	// install only, where the installer runs as root
	if rest, ok := strings.CutPrefix(name, "$root/"); ok {
		if e.Opt.Scope == record.ScopeUser {
			return "", fmt.Errorf("lifecycle: $root is only for a global install: %s", name)
		}
		base := e.Opt.Root
		if base == "" {
			base = "/"
		}
		path := filepath.Join(base, rest)
		if !within(base, path) {
			return "", fmt.Errorf("lifecycle: destination escapes the root: %s", name)
		}
		return path, nil
	}
	return destPath(l, name)
}

// destPath resolves an install destination. A plain relative name is under the
// prefix. A name that starts with $bin, $lib, $data or $config is under that
// directory of the layout, which may lie outside the prefix (a program in
// ~/.local/bin with its data in ~/.myapp, say).
func destPath(l layout.Layout, name string) (string, error) {
	if name == "" {
		return "", errors.New("lifecycle: empty destination path")
	}
	if filepath.IsAbs(name) {
		return "", fmt.Errorf("lifecycle: destination path must be relative: %s", name)
	}
	if strings.HasPrefix(name, "$") {
		head, rest, _ := strings.Cut(name[1:], "/")
		base := map[string]string{"bin": l.Bin, "lib": l.Lib, "data": l.Data, "config": l.Config}[head]
		if base == "" {
			return "", fmt.Errorf("lifecycle: unknown destination %q (use $bin, $lib, $data or $config)", "$"+head)
		}
		path := filepath.Join(base, rest)
		if !within(base, path) {
			return "", fmt.Errorf("lifecycle: destination escapes %s: %s", head, name)
		}
		return path, nil
	}
	path := filepath.Join(l.Prefix, name)
	if !within(l.Prefix, path) {
		return "", fmt.Errorf("lifecycle: destination escapes prefix: %s", name)
	}
	return path, nil
}

func pathDirs(l layout.Layout, dirs []string) ([]string, error) {
	purpose := map[string]string{
		"bin": l.Bin, "lib": l.Lib, "data": l.Data, "config": l.Config,
		"state": l.State, "cache": l.Cache, "opt": l.Opt,
	}
	var out []string
	for _, name := range dirs {
		if p, ok := purpose[name]; ok {
			out = append(out, p)
			continue
		}
		if filepath.IsAbs(name) {
			return nil, fmt.Errorf("lifecycle: PATH directory must be a purpose or relative: %s", name)
		}
		out = append(out, filepath.Join(l.Prefix, name))
	}
	return out, nil
}

func (e *Engine) copyPathRecords(src, dst, mode string) ([]record.FileEntry, error) {
	info, err := os.Stat(src)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		entry, err := e.copyFileRecord(src, dst, mode)
		if err != nil {
			return nil, err
		}
		return []record.FileEntry{entry}, nil
	}
	var out []record.FileEntry
	err = filepath.WalkDir(src, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		entry, err := e.copyFileRecord(path, target, mode)
		if err != nil {
			return err
		}
		out = append(out, entry)
		return nil
	})
	return out, err
}

func (e *Engine) copyFileRecord(src, dst, mode string) (record.FileEntry, error) {
	info, err := os.Stat(src)
	if err != nil {
		return record.FileEntry{}, err
	}
	if info.IsDir() {
		return record.FileEntry{}, fmt.Errorf("lifecycle: source is a directory: %s", src)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return record.FileEntry{}, err
	}
	perm := info.Mode().Perm()
	if perm == 0 {
		perm = 0o644
	}
	if mode != "" {
		n, err := strconv.ParseUint(mode, 8, 32)
		if err != nil {
			return record.FileEntry{}, fmt.Errorf("lifecycle: invalid mode %q", mode)
		}
		perm = os.FileMode(n)
	}
	return writeFileRecord(dst, data, perm)
}

func writeFileRecord(dst string, data []byte, perm os.FileMode) (record.FileEntry, error) {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return record.FileEntry{}, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".lsinst-file-*")
	if err != nil {
		return record.FileEntry{}, err
	}
	name := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			tmp.Close()
			os.Remove(name)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return record.FileEntry{}, err
	}
	if err := tmp.Chmod(perm); err != nil {
		return record.FileEntry{}, err
	}
	if err := tmp.Sync(); err != nil {
		return record.FileEntry{}, err
	}
	if err := tmp.Close(); err != nil {
		return record.FileEntry{}, err
	}
	if err := os.Rename(name, dst); err != nil {
		return record.FileEntry{}, err
	}
	ok = true
	sum := sha256.Sum256(data)
	return record.FileEntry{
		Type:   record.FileRegular,
		Path:   dst,
		SHA256: hex.EncodeToString(sum[:]),
		Mode:   fmt.Sprintf("%04o", perm),
		Size:   int64(len(data)),
	}, nil
}

func (e *Engine) installDesktop(plan *Plan, stage string) ([]record.FileEntry, []string, error) {
	c := e.component
	if c.Install.Desktop == nil {
		return nil, nil, nil
	}
	src, err := stagePath(stage, c.Install.Desktop.File)
	if err != nil {
		return nil, nil, err
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return nil, nil, err
	}
	execPath := filepath.Join(plan.Layout.Bin, appShort(e.Script.Product.Meta))
	if c.Install.Binary != nil && c.Install.Binary.To != "" {
		execPath, err = e.dest(plan.Layout, c.Install.Binary.To)
		if err != nil {
			return nil, nil, err
		}
	}
	dst := filepath.Join(e.desktopDir(plan.Layout), filepath.Base(c.Install.Desktop.File))
	desktopEntry, err := writeFileRecord(dst, []byte(desktop.ReplaceExec(string(data), execPath)), 0o644)
	if err != nil {
		return nil, nil, err
	}
	if err := desktop.ValidateFile(dst); err != nil {
		return nil, nil, err
	}
	files := []record.FileEntry{desktopEntry}
	var icons []string
	if c.Install.Desktop.Icon != "" {
		iconSrc, err := stagePath(stage, c.Install.Desktop.Icon)
		if err == nil {
			iconDst := filepath.Join(e.iconDir(plan.Layout, "256"), filepath.Base(c.Install.Desktop.Icon))
			iconEntry, err := e.copyFileRecord(iconSrc, iconDst, "")
			if err != nil {
				return nil, nil, err
			}
			files = append(files, iconEntry)
			icons = append(icons, iconEntry.Path)
		}
	}
	return files, icons, nil
}

func (e *Engine) installIcons(plan *Plan, stage string) ([]record.FileEntry, error) {
	if e.component.Install.Icon == nil {
		return nil, nil
	}
	var files []record.FileEntry
	for _, size := range e.component.Install.Icon.Sizes {
		name := size + "x" + size + ".png"
		src := filepath.Join(stage, "icons", name)
		if _, err := os.Stat(src); err != nil {
			src = filepath.Join(stage, name)
		}
		if _, err := os.Stat(src); err != nil {
			continue
		}
		dst := filepath.Join(e.iconDir(plan.Layout, size), appShort(e.Script.Product.Meta)+".png")
		entry, err := e.copyFileRecord(src, dst, "")
		if err != nil {
			return nil, err
		}
		files = append(files, entry)
	}
	return files, nil
}

func (e *Engine) dataHome() string {
	if v := e.Opt.Env["XDG_DATA_HOME"]; v != "" {
		return v
	}
	return filepath.Join(e.Env.UserHome, ".local", "share")
}

func (e *Engine) desktopDir(l layout.Layout) string {
	if e.Opt.Scope == record.ScopeUser {
		return filepath.Join(e.dataHome(), "applications")
	}
	if l.Kind == layout.Native {
		return "/usr/share/applications"
	}
	return filepath.Join(l.Prefix, "share", "applications")
}

func (e *Engine) iconDir(l layout.Layout, size string) string {
	if e.Opt.Scope == record.ScopeUser {
		return filepath.Join(e.dataHome(), "icons", "hicolor", size+"x"+size, "apps")
	}
	if l.Kind == layout.Native {
		return filepath.Join("/usr/share/icons/hicolor", size+"x"+size, "apps")
	}
	return filepath.Join(l.Prefix, "share", "icons", "hicolor", size+"x"+size, "apps")
}

func (e *Engine) manDir(l layout.Layout) string {
	if e.Opt.Scope == record.ScopeUser {
		return filepath.Join(e.dataHome(), "man", "man1")
	}
	if l.Kind == layout.Native {
		return "/usr/share/man/man1"
	}
	return filepath.Join(l.Prefix, "share", "man", "man1")
}

func (e *Engine) completionDir(l layout.Layout, shell string) string {
	var rel string
	switch shell {
	case "bash":
		rel = filepath.Join("bash-completion", "completions")
	case "zsh":
		rel = filepath.Join("zsh", "site-functions")
	case "fish":
		rel = filepath.Join("fish", "vendor_completions.d")
	default:
		return ""
	}
	if e.Opt.Scope == record.ScopeUser {
		return filepath.Join(e.dataHome(), rel)
	}
	if l.Kind == layout.Native {
		return filepath.Join("/usr/share", rel)
	}
	return filepath.Join(l.Prefix, "share", rel)
}

func (e *Engine) Log(level, msg string) {
	e.Front.Message(front.Level(level), msg)
}

func (e *Engine) Run(ctx context.Context, spec lua.CommandSpec) (lua.CommandResult, error) {
	if len(spec.Argv) == 0 {
		return lua.CommandResult{}, errors.New("lifecycle: empty command")
	}
	runCtx := ctx
	if spec.Timeout > 0 {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeout(ctx, spec.Timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(runCtx, spec.Argv[0], spec.Argv[1:]...)
	cmd.Dir = spec.Workdir
	if spec.Env != nil {
		cmd.Env = os.Environ()
		for k, v := range spec.Env {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	if spec.Stdin != "" {
		cmd.Stdin = strings.NewReader(spec.Stdin)
	}
	var stdout, stderr strings.Builder
	cmd.Stderr = &stderr
	var err error
	if spec.OnLine != nil {
		var pipe io.ReadCloser
		if pipe, err = cmd.StdoutPipe(); err == nil {
			if err = cmd.Start(); err == nil {
				sc := bufio.NewScanner(pipe)
				sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
				for sc.Scan() {
					stdout.WriteString(sc.Text() + "\n")
					spec.OnLine(sc.Text())
				}
				err = cmd.Wait()
			}
		}
	} else {
		cmd.Stdout = &stdout
		err = cmd.Run()
	}
	res := lua.CommandResult{Stdout: stdout.String(), Stderr: stderr.String()}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			res.ExitCode = exitErr.ExitCode()
			if spec.AllowFailure {
				return res, nil
			}
		}
		if res.Stderr != "" {
			return res, fmt.Errorf("command %s: %w: %s", spec.Argv[0], err, strings.TrimSpace(res.Stderr))
		}
		return res, fmt.Errorf("command %s: %w", spec.Argv[0], err)
	}
	return res, nil
}

func (e *Engine) Download(ctx context.Context, spec lua.DownloadSpec) (string, error) {
	return e.Fetch.Download(ctx, spec.URL, spec.Dest, spec.SHA256)
}

func (e *Engine) Unpack(ctx context.Context, archivePath, dest string) error {
	_, err := archive.Extract(archivePath, dest)
	return err
}

func (e *Engine) Record() (*record.Record, error) {
	if e.Existing == nil {
		return nil, nil
	}
	return e.Existing, nil
}

func (e *Engine) InstallFiles(ctx context.Context, actions []model.FileAction) error {
	if e.staging == "" {
		return errors.New("lifecycle: install_files is only available during install")
	}
	for _, action := range actions {
		src, err := stagePath(e.staging, action.From)
		if err != nil {
			return err
		}
		dst, err := e.dest(e.layoutForFiles(), action.To)
		if err != nil {
			return err
		}
		entry, err := e.copyFileRecord(src, dst, action.Mode)
		if err != nil {
			return err
		}
		e.extra = append(e.extra, entry)
	}
	return nil
}

func (e *Engine) layoutForFiles() layout.Layout {
	// install_files hooks run inside a resolved install; the current layout is
	// reconstructed from the plan through the environment. This method is only
	// used by hooks, which have the same scope as the active install.
	// The concrete layout is set by the caller before invoking the hook.
	return e.activeLayout
}

type CheckResult struct {
	App     string `json:"app"`
	Current string `json:"current"`
	Latest  string `json:"latest"`
	Channel string `json:"channel"`
	Policy  string `json:"policy"`
	Newer   bool   `json:"newer"`
	Action  string `json:"action"`
}

func Check(ctx context.Context, store *registry.Store, opt Options, app string) (CheckResult, error) {
	rec, err := store.Load(app)
	if err != nil {
		return CheckResult{}, err
	}
	res := CheckResult{App: rec.App, Current: rec.Version, Channel: rec.Channel, Policy: string(rec.UpdatePolicy)}
	if rec.Source == nil {
		return res, errors.New("lifecycle: record has no source")
	}
	switch rec.Source.Provider {
	case "github":
		p := &release.GitHub{Repo: rec.Source.Repo, APIBase: opt.Env["LSINST_API_BASE"], WebBase: opt.Env["LSINST_WEB_BASE"], ReleaseBase: opt.Env["LSINST_RELEASE_BASE"], HTTP: opt.HTTP, UserAgent: "lsinst"}
		rels, err := p.Releases(ctx)
		if err != nil {
			return res, err
		}
		rel, err := release.PickLatest(rels, res.Channel)
		if err != nil {
			return res, err
		}
		res.Latest = rel.Version()
	case "path":
		p := &release.Path{Dir: rec.Source.Path, Version: rec.Version, AssetName: rec.Source.Asset}
		rels, err := p.Releases(ctx)
		if err != nil {
			return res, err
		}
		rel, err := release.PickLatest(rels, "newest")
		if err != nil {
			return res, err
		}
		res.Latest = rel.Version()
	default:
		return res, fmt.Errorf("lifecycle: cannot check provider %q", rec.Source.Provider)
	}
	res.Newer = semver.Newer(rec.Version, res.Latest)
	switch rec.UpdatePolicy {
	case record.UpdateSelf:
		res.Action = "lsinst update " + app
	case record.UpdatePackageManager:
		res.Action = "use the system package manager"
	case record.UpdateManual:
		res.Action = "download the new release"
	default:
		res.Action = "no action"
	}
	return res, nil
}

func Uninstall(ctx context.Context, store *registry.Store, f front.Front, app string) error {
	rec, err := store.Load(app)
	if err != nil {
		return err
	}
	if rec.ManagedBy != nil {
		return fmt.Errorf("lifecycle: %s is owned by %s; use the package manager", rec.App, *rec.ManagedBy)
	}
	if rec.UpdatePolicy == record.UpdatePackageManager {
		return fmt.Errorf("lifecycle: %s is package-managed", rec.App)
	}
	f.Progress(front.ProgressEvent{Step: "Removing the PATH entries", Current: 1, Total: 3})
	for _, entry := range rec.Integration.PathEntries {
		if entry.Status != record.PathAdded {
			continue
		}
		if err := shellpath.Remove(entry); err != nil {
			f.Message(front.LevelWarn, fmt.Sprintf("PATH cleanup for %s: %v", entry.Dir, err))
		}
	}
	// what the install put where the record has no file for: the script asked for these to run first
	f.Progress(front.ProgressEvent{Step: "Removing what the installer set up", Current: 2, Total: 3})
	for _, c := range rec.Uninstall {
		if len(c.Argv) == 0 {
			continue
		}
		timeout := time.Minute
		if d, err := time.ParseDuration(c.Timeout); err == nil && d > 0 {
			timeout = d
		}
		cctx, cancel := context.WithTimeout(ctx, timeout)
		out, err := exec.CommandContext(cctx, c.Argv[0], c.Argv[1:]...).CombinedOutput()
		cancel()
		if err != nil {
			f.Message(front.LevelWarn, fmt.Sprintf("%s: %v", filepath.Base(c.Argv[0]), err))
			continue
		}
		if text := strings.TrimSpace(string(out)); text != "" {
			f.Message(front.LevelInfo, text)
		}
	}
	f.Progress(front.ProgressEvent{Step: "Removing the files", Current: 3, Total: 3})
	for i := len(rec.Files) - 1; i >= 0; i-- {
		file := rec.Files[i]
		if file.Type == record.FileDir {
			continue
		}
		if file.Config && !unchanged(file) {
			f.Message(front.LevelInfo, file.Path+" was changed, so it is left in place")
			continue
		}
		if err := os.Remove(file.Path); err != nil && !os.IsNotExist(err) {
			f.Message(front.LevelWarn, fmt.Sprintf("remove %s: %v", file.Path, err))
		}
		removeEmptyParents(filepath.Dir(file.Path), rec.Prefix)
	}
	if err := store.Delete(rec.App); err != nil {
		return err
	}
	f.Info("Uninstalled", fmt.Sprintf("%s %s", rec.Name, rec.Version))
	return nil
}

// protectedDirs are folders an uninstall never removes, empty or not: the ones every program shares.
func protectedDirs() map[string]bool {
	out := map[string]bool{"/": true, ".": true}
	for _, d := range []string{"/usr", "/usr/local", "/usr/local/bin", "/usr/local/lib", "/usr/local/share", "/usr/bin", "/usr/lib", "/usr/share",
		"/etc", "/opt", "/var", "/var/lib", "/home", "/root", "/tmp"} {
		out[d] = true
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		for _, rel := range []string{"", ".local", ".local/bin", ".local/lib", ".local/share", ".local/share/applications", ".local/share/icons",
			".local/state", ".config", ".cache", "Desktop", "bin"} {
			out[filepath.Join(home, rel)] = true
		}
	}
	return out
}

// sharedName says whether a folder is called what the standard shared folders are called (bin, lib, share, etc...),
// wherever it is: such a folder is never an app's own, so an uninstall leaves it even when it is empty (a staged or
// custom root has them too, and /usr/local/bin must not vanish because the last program in it went).
func sharedName(dir string) bool {
	switch filepath.Base(dir) {
	case "bin", "sbin", "lib", "lib32", "lib64", "libexec", "share", "etc", "include", "var", "opt", "usr", "local",
		"applications", "icons", "hicolor", "state", "config", ".config", ".local", ".cache", "Desktop", "home", "tmp", "mime", "man":
		return true
	}
	return false
}

// pruneEmptyDirs removes dir and the folders above it while they are empty (so what an install made, like the folder
// for a program's scripts, goes when its last file does), and stops at the first one that is not empty or is shared.
func pruneEmptyDirs(dir string, protected map[string]bool) {
	for {
		dir = filepath.Clean(dir)
		if protected[dir] || sharedName(dir) {
			return
		}
		if err := os.Remove(dir); err != nil { // fails while it holds anything
			return
		}
		dir = filepath.Dir(dir)
	}
}

// removeEmptyParents removes the folders an install made once they hold nothing, up to the install's own prefix (which
// stays): never a shared folder, and never one that is not empty (os.Remove does not remove those).
func removeEmptyParents(dir, stop string) {
	protected := protectedDirs()
	protected[filepath.Clean(stop)] = true
	pruneEmptyDirs(dir, protected)
}

func within(base, target string) bool {
	base = filepath.Clean(base)
	target = filepath.Clean(target)
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func names(files []record.FileEntry) []string {
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.Path)
	}
	return out
}

func dedupePathEntries(in []record.PathEntry) []record.PathEntry {
	seen := map[string]bool{}
	out := make([]record.PathEntry, 0, len(in))
	for _, p := range in {
		key := p.Dir + "\x00" + p.Profile
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, p)
	}
	return out
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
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

func (e *Engine) Shortcut(spec lua.ShortcutSpec) (string, error) {
	var dir string
	if spec.Where == "desktop" {
		dir = userDesktopDir(e.Env.UserHome)
	} else {
		dir = e.desktopDir(e.activeLayout)
	}
	exec := e.expandPaths(spec.Exec)
	icon := spec.Icon
	var b strings.Builder
	b.WriteString("[Desktop Entry]\nType=Application\n")
	fmt.Fprintf(&b, "Name=%s\n", spec.Name)
	if spec.Comment != "" {
		fmt.Fprintf(&b, "Comment=%s\n", spec.Comment)
	}
	fmt.Fprintf(&b, "Exec=%s\n", desktop.QuoteExec(exec))
	if icon != "" {
		fmt.Fprintf(&b, "Icon=%s\n", e.expandPaths(icon))
	}
	b.WriteString("Terminal=false\nStartupNotify=true\n")
	if spec.Categories != "" {
		fmt.Fprintf(&b, "Categories=%s\n", spec.Categories)
	}
	name := strings.ToLower(strings.NewReplacer(" ", "-", "/", "-").Replace(spec.Name)) + ".desktop"
	dst := filepath.Join(dir, name)
	entry, err := writeFileRecord(dst, []byte(b.String()), 0o755)
	if err != nil {
		return "", err
	}
	if spec.Where == "desktop" {
		_ = gioTrust(dst)
	}
	e.extra = append(e.extra, entry)
	return dst, nil
}

// expandPaths replaces $bin, $lib, $data, $prefix and similar with the active layout.
func (e *Engine) expandPaths(s string) string {
	l := e.activeLayout
	return strings.NewReplacer(
		"$bin", l.Bin, "$lib", l.Lib, "$data", l.Data, "$config", l.Config,
		"$prefix", l.Prefix, "$home", e.Env.UserHome,
	).Replace(s)
}

func userDesktopDir(home string) string {
	if out, err := exec.Command("xdg-user-dir", "DESKTOP").Output(); err == nil {
		if d := strings.TrimSpace(string(out)); d != "" && d != home {
			return d
		}
	}
	if body, err := os.ReadFile(filepath.Join(home, ".config", "user-dirs.dirs")); err == nil {
		for _, line := range strings.Split(string(body), "\n") {
			if strings.HasPrefix(line, "XDG_DESKTOP_DIR=") {
				v := strings.Trim(strings.TrimPrefix(line, "XDG_DESKTOP_DIR="), "\"")
				v = strings.ReplaceAll(v, "$HOME", home)
				if v != "" {
					return v
				}
			}
		}
	}
	return filepath.Join(home, "Desktop")
}

// gioTrust marks a launcher on the desktop as trusted, so it shows as an icon and
// starts without an "untrusted launcher" prompt: GNOME and Cinnamon read
// metadata::trusted, XFCE reads metadata::xfce-exe-checksum (the file's SHA-256).
// Best effort: it needs gio and a session bus, which a desktop session has.
func gioTrust(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	first := exec.Command("gio", "set", path, "metadata::trusted", "true").Run()
	second := exec.Command("gio", "set", "-t", "string", path, "metadata::xfce-exe-checksum", hex.EncodeToString(sum[:])).Run()
	if first != nil && second != nil {
		return first
	}
	return nil
}

// AtUninstall keeps a command for the install record; the uninstall runs it.
func (e *Engine) AtUninstall(argv []string, timeout time.Duration) error {
	e.atUninstall = append(e.atUninstall, record.Command{Argv: slices.Clone(argv), Timeout: timeout.String()})
	return nil
}

func (e *Engine) InstallFile(spec lua.FileSpec) error {
	if e.activeLayout.Prefix == "" {
		return errors.New("lifecycle: install_file is only available during install")
	}
	dst, err := e.dest(e.activeLayout, spec.To)
	if err != nil {
		return err
	}
	// a file the person may edit is not overwritten: what they changed stays, and an install of the
	// same thing again leaves it be
	if spec.Config {
		if _, err := os.Lstat(dst); err == nil {
			e.Front.Message(front.LevelInfo, dst+" already exists; left as it is")
			return nil
		}
	}
	var entry record.FileEntry
	if spec.From != "" {
		entry, err = e.copyFileRecord(spec.From, dst, spec.Mode)
	} else {
		perm := os.FileMode(0o644)
		if spec.Mode != "" {
			n, perr := strconv.ParseUint(spec.Mode, 8, 32)
			if perr != nil {
				return fmt.Errorf("lifecycle: invalid mode %q", spec.Mode)
			}
			perm = os.FileMode(n)
		}
		entry, err = writeFileRecord(dst, spec.Content, perm)
	}
	if err != nil {
		return err
	}
	entry.Config = spec.Config
	e.extra = append(e.extra, entry)
	return nil
}

// unchanged reports whether the file at path still has the recorded content.
func unchanged(f record.FileEntry) bool {
	if f.SHA256 == "" {
		return true
	}
	data, err := os.ReadFile(f.Path)
	if err != nil {
		return true
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]) == f.SHA256
}

func name(p *Plan) string {
	if p.Title != "" {
		return p.Title
	}
	return p.Component
}

// checkSystemLibraries looks for shared libraries an installed program cannot find
// and tells the person what to install, using the package names the script gives
// for their distribution. It never fails the install: the program is in place and
// the libraries can be added afterwards.
func (e *Engine) checkSystemLibraries(c model.Component, plan *Plan) {
	if c.Install.Binary == nil || plan.Scope == record.ScopeStaged {
		return
	}
	ldd, err := exec.LookPath("ldd")
	if err != nil {
		return
	}
	bin, err := e.dest(plan.Layout, c.Install.Binary.To)
	if err != nil {
		return
	}
	out, _ := exec.Command(ldd, bin).CombinedOutput()
	var missing []string
	for _, line := range strings.Split(string(out), "\n") {
		if lib, _, ok := strings.Cut(line, "=> not found"); ok {
			missing = append(missing, strings.TrimSpace(lib))
		}
	}
	if len(missing) == 0 {
		return
	}
	msg := fmt.Sprintf("%s needs system libraries that are not installed (%s).", name(plan), strings.Join(missing, ", "))
	var pkgs []string
	for _, d := range append([]string{e.Env.Distro}, e.Env.DistroLike...) {
		if p := c.Requires.Packages[d]; len(p) > 0 {
			pkgs = p
			break
		}
	}
	if cmd := installCommand(e.Env.PackageManager, pkgs); cmd != "" {
		msg += " Install them with: " + cmd
	}
	e.Front.Message(front.LevelWarn, msg)
}

func installCommand(manager string, pkgs []string) string {
	if len(pkgs) == 0 {
		return ""
	}
	list := strings.Join(pkgs, " ")
	switch manager {
	case "apt-get":
		return "sudo apt install " + list
	case "dnf":
		return "sudo dnf install " + list
	case "pacman":
		return "sudo pacman -S " + list
	case "apk":
		return "sudo apk add " + list
	}
	return ""
}
