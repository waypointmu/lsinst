package lifecycle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/lsinst/internal/archive"
	"github.com/waypointmu/lsinst/internal/detect"
	"github.com/waypointmu/lsinst/internal/fetch"
	"github.com/waypointmu/lsinst/internal/front"
	"github.com/waypointmu/lsinst/internal/layout"
	"github.com/waypointmu/lsinst/internal/lua"
	"github.com/waypointmu/lsinst/internal/model"
	"github.com/waypointmu/lsinst/internal/record"
	"github.com/waypointmu/lsinst/internal/registry"
	"github.com/waypointmu/lsinst/internal/release"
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
}

type Plan struct {
	App         string             `json:"app"`
	Name        string             `json:"name"`
	Version     string             `json:"version"`
	Scope       record.Scope       `json:"scope"`
	Method      record.Method      `json:"method"`
	Layout      layout.Layout      `json:"layout"`
	Component   string             `json:"component"`
	Release     release.Release    `json:"release"`
	Asset       release.Asset      `json:"asset"`
	Checksums   map[string]string  `json:"checksums,omitempty"`
	Channel     string             `json:"channel"`
	Paths       map[string]string  `json:"paths"`
	PathEntries []record.PathEntry `json:"path_entries,omitempty"`
	DryRun      bool               `json:"dry_run"`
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
	component    model.Component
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
	e.component = selectComponent(script.Product.Components)
	return e, nil
}

func (e *Engine) Resolve(ctx context.Context) (*Plan, error) {
	c := e.component
	meta := e.Script.Product.Meta
	app := appShort(meta)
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
	kind := e.Opt.LayoutKind
	if kind == "" {
		kind = e.Script.Product.Layout.Kind
	}
	if kind == "" {
		switch scope {
		case record.ScopeUser:
			kind = layout.XDG
		default:
			kind = layout.FHS
		}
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
	prefix := e.Opt.Prefix
	if prefix == "" {
		prefix = overrides.Prefix
	}
	if prefix != "" {
		overrides.Prefix = prefix
	}
	lay, err := layout.Resolve(layout.Inputs{
		Kind:      kind,
		App:       app,
		UserHome:  e.Env.UserHome,
		AppHome:   e.Script.Product.Layout.Home,
		Prefix:    prefix,
		Root:      e.Opt.Root,
		Env:       e.Opt.Env,
		Overrides: overrides,
	})
	if err != nil {
		return nil, err
	}

	provider, err := e.provider(c.Source)
	if err != nil {
		return nil, err
	}
	rels, err := provider.Releases(ctx)
	if err != nil {
		return nil, err
	}
	channel := e.Opt.Channel
	if channel == "" {
		channel = "stable"
	}
	var rel release.Release
	if e.Opt.Version != "" {
		rel, err = release.FindVersion(rels, e.Opt.Version)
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
		return nil, fmt.Errorf("lifecycle: source checksums file is required")
	}
	sums, err := provider.Checksums(ctx, rel, c.Source.Checksums)
	if err != nil {
		return nil, err
	}

	plan := &Plan{
		App:       meta.ID,
		Name:      meta.Name,
		Version:   rel.Version(),
		Channel:   channel,
		Scope:     scope,
		Method:    method,
		Layout:    lay,
		Component: c.ID,
		Release:   rel,
		Asset:     asset,
		Checksums: sums,
		Paths:     paths(lay),
		DryRun:    e.Opt.DryRun,
	}
	if c.Install.Path != nil && scope == record.ScopeUser {
		dirs, err := pathDirs(lay, c.Install.Path.Dirs)
		if err != nil {
			return nil, err
		}
		for _, dir := range dirs {
			entry := record.PathEntry{Dir: dir, Shell: e.Env.Shell, Status: record.PathAdded}
			if e.Opt.NoAddPath {
				entry.Status = record.PathDeclined
			} else if e.Env.HasPath(dir) {
				entry.Status = record.PathAlreadyPresent
			}
			plan.PathEntries = append(plan.PathEntries, entry)
		}
	}
	return plan, nil
}

func (e *Engine) Install(ctx context.Context) error {
	plan, err := e.Resolve(ctx)
	if err != nil {
		return err
	}
	if e.Opt.DryRun {
		e.Front.Info("Plan", fmt.Sprintf("%s %s -> %s (%s/%s)", plan.Name, plan.Version, plan.Layout.Prefix, plan.Scope, plan.Method))
		return nil
	}
	if e.Existing != nil {
		if e.Existing.ManagedBy != nil {
			return fmt.Errorf("lifecycle: %s is owned by %s; use the package manager", e.Existing.App, *e.Existing.ManagedBy)
		}
		if e.Existing.UpdatePolicy == record.UpdatePackageManager {
			return fmt.Errorf("lifecycle: %s is package-managed and cannot be replaced by lsinst", e.Existing.App)
		}
		if e.Existing.Scope != plan.Scope {
			return fmt.Errorf("lifecycle: existing install uses scope %s, not %s", e.Existing.Scope, plan.Scope)
		}
		if e.Existing.Version != "" && !semver.Newer(e.Existing.Version, plan.Version) && e.Existing.Version != plan.Version {
			e.Front.Message(front.LevelWarn, fmt.Sprintf("existing version %s is newer than %s", e.Existing.Version, plan.Version))
		}
	}

	tmp, err := os.MkdirTemp("", "lsinst-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	sum := plan.Checksums[plan.Asset.Name]
	if sum == "" && !e.Opt.AllowUnverified {
		return fmt.Errorf("lifecycle: %s has no checksum entry", plan.Asset.Name)
	}
	if sum == "" {
		e.Front.Message(front.LevelWarn, "installing an unverified artifact")
	}
	artifact := filepath.Join(tmp, plan.Asset.Name)
	e.Front.Progress(front.ProgressEvent{Step: "fetching " + plan.Asset.Name})
	if _, err := e.Fetch.Download(ctx, plan.Asset.URL, artifact, sum); err != nil {
		return err
	}
	stage := filepath.Join(tmp, "stage")
	e.Front.Progress(front.ProgressEvent{Step: "unpacking"})
	switch e.component.Payload.Kind {
	case "", "archive":
		if _, err := archive.Extract(artifact, stage); err != nil {
			return err
		}
	default:
		return fmt.Errorf("lifecycle: payload kind %q is not implemented yet", e.component.Payload.Kind)
	}

	e.staging = stage
	e.activeLayout = plan.Layout
	e.extra = nil
	defer func() { e.staging = ""; e.activeLayout = layout.Layout{} }()

	hookCtx := e.luaContext("install", plan)
	if err := e.Script.CallHook(ctx, "pre_install", hookCtx); err != nil {
		return err
	}
	e.Front.Progress(front.ProgressEvent{Step: "installing files"})
	files, desktop, icons, err := e.apply(plan, stage)
	if err != nil {
		return err
	}
	files = append(files, e.extra...)
	entries, err := e.integratePath(ctx, plan)
	if err != nil {
		return err
	}
	if err := e.Script.CallHook(ctx, "post_install", hookCtx); err != nil {
		return err
	}
	rec := e.buildRecord(plan, files, desktop, icons, entries)
	if err := e.Store.Save(rec); err != nil {
		return err
	}
	if e.Existing != nil {
		e.removeOldFiles(*e.Existing, rec)
	}
	e.Front.Info("Installed", fmt.Sprintf("%s %s in %s", rec.Name, rec.Version, rec.Prefix))
	return nil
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
		dst, err := destPath(lay, c.Install.Binary.To)
		if err != nil {
			return nil, nil, nil, err
		}
		entry, err := e.copyFileRecord(src, dst, "")
		if err != nil {
			return nil, nil, nil, err
		}
		files = append(files, entry)
	}
	for _, action := range c.Install.Files {
		src, err := stagePath(stage, action.From)
		if err != nil {
			return nil, nil, nil, err
		}
		dst, err := destPath(lay, action.To)
		if err != nil {
			return nil, nil, nil, err
		}
		entry, err := e.copyFileRecord(src, dst, action.Mode)
		if err != nil {
			return nil, nil, nil, err
		}
		files = append(files, entry)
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
	target := shellpath.Target(e.Opt.PathTarget)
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
		if !e.Opt.Yes {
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

func (e *Engine) buildRecord(plan *Plan, files []record.FileEntry, desktop, icons []string, paths []record.PathEntry) record.Record {
	now := time.Now().UTC()
	created := now
	if e.Existing != nil && !e.Existing.CreatedAt.IsZero() {
		created = e.Existing.CreatedAt
	}
	var managed *string
	if e.Existing != nil {
		managed = e.Existing.ManagedBy
	}
	rec := record.Record{
		Format:       record.FormatV1,
		App:          plan.App,
		Name:         plan.Name,
		Version:      plan.Version,
		Scope:        plan.Scope,
		Method:       plan.Method,
		ManagedBy:    managed,
		UpdatePolicy: derivePolicy(plan.Scope, plan.Method, e.component.Update.Policy, managed),
		Channel:      plan.Channel,
		Prefix:       plan.Layout.Prefix,
		Layout:       plan.Layout.Kind,
		Paths:        plan.Paths,
		Source: &record.Source{
			Provider: e.component.Source.Provider,
			Repo:     e.component.Source.Repo,
			Path:     e.component.Source.Path,
			URL:      e.component.Source.URL,
			Tag:      plan.Release.Tag,
			Asset:    plan.Asset.Name,
			SHA256:   plan.Checksums[plan.Asset.Name],
		},
		Components: []record.Component{{ID: e.component.ID, Version: plan.Version}},
		Files:      files,
		Integration: record.Integration{
			Desktop:     desktop,
			Icons:       icons,
			PathEntries: paths,
		},
		CreatedAt: created,
		UpdatedAt: now,
		Generator: "lsinst dev",
		Previous:  e.Existing,
	}
	return rec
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
		return &release.Path{
			Dir:       src.Path,
			Version:   e.Script.Product.Meta.Version,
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
	}
}

func selectComponent(components []model.Component) model.Component {
	for _, c := range components {
		if c.Default {
			return c
		}
	}
	if len(components) > 0 {
		return components[0]
	}
	return model.Component{}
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
	for _, dir := range []string{l.Bin, l.Lib, l.Data, l.Config, l.State, l.Cache, l.Opt} {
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

func destPath(l layout.Layout, name string) (string, error) {
	if name == "" {
		return "", errors.New("lifecycle: empty destination path")
	}
	if filepath.IsAbs(name) {
		return "", fmt.Errorf("lifecycle: destination path must be relative: %s", name)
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
		execPath, err = destPath(plan.Layout, c.Install.Binary.To)
		if err != nil {
			return nil, nil, err
		}
	}
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "Exec=") {
			lines[i] = "Exec=" + execPath
		}
	}
	dst := filepath.Join(e.desktopDir(plan.Layout), filepath.Base(c.Install.Desktop.File))
	desktopEntry, err := writeFileRecord(dst, []byte(strings.Join(lines, "\n")), 0o644)
	if err != nil {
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
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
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
		dst, err := destPath(e.layoutForFiles(), action.To)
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
	for _, entry := range rec.Integration.PathEntries {
		if entry.Status != record.PathAdded {
			continue
		}
		if err := shellpath.Remove(entry); err != nil {
			f.Message(front.LevelWarn, fmt.Sprintf("PATH cleanup for %s: %v", entry.Dir, err))
		}
	}
	for i := len(rec.Files) - 1; i >= 0; i-- {
		file := rec.Files[i]
		if file.Type == record.FileDir {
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

func removeEmptyParents(dir, stop string) {
	stop = filepath.Clean(stop)
	for {
		dir = filepath.Clean(dir)
		if dir == stop || dir == "/" || dir == "." || !within(stop, dir) {
			return
		}
		if err := os.Remove(dir); err != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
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
